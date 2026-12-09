import { w2ui, w2tooltip, w2utils, query } from './w2ui.es6.min.js'

const darkThemeStorageKey = 'w2ui-theme'
const darkThemeChangeEvent = 'w2ui:dark-theme-change'

export const localeWeekStartsStorageKey = 'w2ui-locale-week-starts'
export const localeDateFormatStorageKey = 'w2ui-locale-date-format'
export const localeDatetimeFormatStorageKey = 'w2ui-locale-datetime-format'
export const localeTimeFormatStorageKey = 'w2ui-locale-time-format'

export function getStorageItem(key) {
  try {
    return localStorage.getItem(key)
  } catch (_err) {
    return null
  }
}

export function isDarkTheme() {
  return document.documentElement.classList.contains('dark')
}

export function setDarkTheme(isDark) {
  document.documentElement.classList.toggle('dark', isDark)
  window.dispatchEvent(new CustomEvent(darkThemeChangeEvent, { detail: { isDark } }))
  try {
    localStorage.setItem(darkThemeStorageKey, isDark ? 'dark' : 'light')
  } catch (_err) { }
}

export function onDarkThemeChange(listener) {
  const handleThemeChange = isDark => listener(Boolean(isDark))
  const handleCustomThemeChange = event => handleThemeChange(event.detail?.isDark)
  window.addEventListener(darkThemeChangeEvent, handleCustomThemeChange)
  return () => {
    window.removeEventListener(darkThemeChangeEvent, handleCustomThemeChange)
  }
}

export function w2init() {
  window.w2ui = w2ui
  window.w2tooltip = w2tooltip
  w2utils.settings.dataType = 'JSON'
  w2utils.formatters['text'] = (_, extra) => w2utils.encodeTags(String(extra.value ?? ''))
  w2utils.formatters['dropdown'] = (_, extra) => w2utils.encodeTags(String(extra.value?.text ?? ''))
  w2utils.formatters['nullable'] = (row, extra) => {
    const value = row[extra.field] // nullable
    return value == null ? `<span style="font-style: italic; color: darkgrey;">NULL</span>` : w2utils.encodeTags(String(extra.value))
  }
  const tooltipSpan = value => {
    const text = w2utils.encodeTags(String(value ?? ''))
    const encodedBase64 = btoa(encodeURIComponent(text))
    return `<span onmouseenter="w2tooltip.show(this, {'html': decodeURIComponent(atob(('${encodedBase64}'))), 'name': 'tooltip'})" onmouseleave="w2tooltip.hide('tooltip')">${text}</span>`
  }
  w2utils.formatters['text-tooltip'] = (_, extra) => tooltipSpan(extra.value)
  w2utils.formatters['dropdown-tooltip'] = (_, extra) => extra.value?.text == null ? null : tooltipSpan(extra.value.text)
  w2utils.formatters['dropdown-multi'] = (_, extra) => {
    let result = ''
    for (const el of extra.value ?? []) {
      const text = w2utils.encodeTags(String(el.text ?? ''))
      result += `<span style="color: var(--w2-text); background-color: var(--w2-surface-muted, #eff3f5); border: 1px solid var(--w2-border, #b4d0de); border-radius: 15px; margin: 0 3px 0 3px; padding: 2px 12px; font-size: 11px;">${text}</span>`
    }
    return result
  }
  // empty and null values render nothing instead of a broken <img src="null">
  const iconFormatter = size => (_, extra) => extra.value
    ? `<img src="${w2utils.encodeTags(extra.value)}" style="display:block; max-width: ${size}px; max-height: ${size}px; margin: auto;"/>`
    : null
  w2utils.formatters['icon'] = iconFormatter(24)
  w2utils.formatters['icon-sm'] = iconFormatter(16)
  w2utils.formatters['icon-lg'] = iconFormatter(72)
  // yyyy-mm-dd hh:mi:ss in the browser's time zone (ISO 8601 with a space instead of T)
  const isoFormatter = ms => (_, extra) => {
    const d = new Date(extra.value ?? NaN) // new Date(null) would be 1970
    if (Number.isNaN(d.getTime())) {
      return w2utils.encodeTags(String(extra.value ?? ''))
    }
    const pad = (n, l = 2) => String(n).padStart(l, '0')
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ` +
      `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}` +
      (ms ? `.${pad(d.getMilliseconds(), 3)}` : '')
  }
  w2utils.formatters['datetime-iso'] = isoFormatter(false)
  w2utils.formatters['datetime-iso-ms'] = isoFormatter(true)
  setDarkTheme(getStorageItem(darkThemeStorageKey) == 'dark')
}

// the last options passed to w2initLocale, reused when the locale popup reapplies settings
let localeOpts = {}

export function w2initLocale(opts = localeOpts) {
  localeOpts = opts
  const { defaultWeekStarts, defaultDateFormat, defaultDatetimeFormat, defaultTimeFormat } = opts
  w2utils.locale({
    weekStarts: getStorageItem(localeWeekStartsStorageKey) ?? defaultWeekStarts ?? 'S',
    dateFormat: getStorageItem(localeDateFormatStorageKey) ?? defaultDateFormat ?? 'yyyy-MM-dd',
    datetimeFormat: getStorageItem(localeDatetimeFormatStorageKey) ?? defaultDatetimeFormat ?? 'yyyy-mm-dd|hh24:mi:ss',
    timeFormat: getStorageItem(localeTimeFormatStorageKey) ?? defaultTimeFormat ?? 'hh24:mi:ss',
  })
}

export async function w2fetch(opts = {}) {
  const { owner, reload } = opts
  return request(opts, async res => {
    const result = await res.json()
    if (owner) {
      if (result.message) {
        owner.message(result.message)
      }
      if (reload) {
        owner.reload()
      }
    }
    return result
  })
}

export async function w2download(opts = {}) {
  return request(opts, async res => {
    const blob = await res.blob()
    const objectUrl = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = objectUrl
    // without a name, use the file name the server sends
    a.download = opts.name ?? res.headers.get('Content-Disposition')?.match(/filename="?([^";]+)/)?.[1] ?? ''
    a.click()
    URL.revokeObjectURL(objectUrl)
  })
}

// request locks owner while fetching, passes a successful response to read,
// and shows errors on owner (or throws them when there is no owner)
async function request(opts, read) {
  const { owner, lock, url, method, headers, body, signal } = opts
  if (owner && lock) {
    owner.lock({ spinner: true, msg: lock })
  }
  try {
    const res = await fetch(url, { method, headers, body, signal })
    if (!res.ok) {
      const err = await res.json().catch(() => {
        return { message: res.statusText }
      })
      throw new Error(err.message)
    }
    return await read(res)
  }
  catch (err) {
    if (owner) {
      owner.message(err.toString())
    } else {
      throw err
    }
  }
  finally {
    if (owner && lock) {
      owner.unlock()
    }
  }
}

export function w2upload(opts = {}) {
  const { accept, multiple } = opts
  const input = document.createElement('input')
  input.type = 'file'
  if (accept) {
    input.accept = accept
  }
  if (multiple) {
    input.multiple = true
  }
  input.onchange = async event => {
    const body = new FormData()
    for (const file of event.target.files) {
      body.append('files[]', file)
    }
    await w2fetch({ ...opts, body })
  }
  input.click()
}

export async function w2reorder(event, opts = {}) {
  const result = await w2fetch({
    ...opts,
    owner: event.owner,
    lock: 'Reordering...',
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(event.detail),
  })
  if (!result) {
    event.owner.reload()
  }
}

export function registerSidebarSearch(sidebar) {
  // Normalize the string to ensure consistent comparison (garumzīmes)
  const normalize = str => str?.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase()
  return function(value) {
    const search = normalize(value)
    sidebar.expandAll()
    sidebar.search(value, (_, node) => {
      // node text is HTML-escaped, so decode it before comparing with the typed value
      const text = normalize(w2utils.decodeTags(node.text))
      const parentText = normalize(w2utils.decodeTags(node.parent.text))
      return text.includes(search) || parentText?.includes(search)
    })
  }
}

export function boolOptions() {
  return { items: [{ id: '1', text: 'True' }, { id: '0', text: 'False' }] }
}

export function remoteListOptions(url, opts = {}) {
  const {
    type = 'list',
    recId = 'id',
    match = 'contains',
    align = 'left',
    cacheMax = 500,
    minLength = 0,
    openOnFocus = true,
  } = opts
  return {
    url: url,
    type: type,
    recId: recId,
    match: match,
    align: align,
    cacheMax: cacheMax,
    minLength: minLength,
    openOnFocus: openOnFocus,
    renderDrop: value => w2utils.encodeTags(value?.text),
  }
}

export async function reloadOnSuccess(event) {
  await event.complete
  if (event.detail.data?.status == 'success') {
    event.owner.reload()
  }
}

export function searchAllFilter(event) {
  if (event.detail.searchField == 'all') {
    const fields = event.owner.columns.filter(x => x.searchAll).map(x => x.field)
    event.detail.searchData = event.detail.searchData.filter(x => fields.includes(x.field))
  }
}

export function doubleClickNonEditable(event, fn) {
  const isEditable = column => Object.keys(column.editable).length > 0
  if (!isEditable(event.owner.columns[event.detail.column])) {
    fn(event)
  }
}

export async function colorizeGridRows(event, fn) {
  await event.complete
  event.detail.data?.records?.forEach(x => {
    const color = fn(x)
    if (color != null) {
      // recid holds the row id whatever the grid's id field is called
      const row = event.owner.get(x.recid)
      row.w2ui ??= {}
      row.w2ui.style = `color: ${color} !important;`
      event.owner.refreshRow(x.recid)
    }
  })
}

// Fills form with a copy of the selected grid row, so unsaved edits stay out of the grid.
// Reload the grid after a successful save, e.g. in the form's onSave: grid.reload()
// (the form record holds dates as display text, so it should not be copied back into the grid)
export async function setFormRecordFromGridSelection(event, form) {
  await event.complete
  const selection = event.owner.getSelection()
  const id = selection.length == 1 ? selection[0] : null
  if (id == null) {
    form.recid = null
    form.clear()
  } else {
    // a copy, so unsaved form edits do not show up in the grid
    form.recid = id
    form.record = w2utils.clone(event.owner.get(id))
    formatDates(form.fields, form.record)
    form.refresh()
  }
}

// Form date and datetime fields hold text in the user's format and time zone, while w2.UnixTime
// sends and reads RFC 3339 in UTC. formatFormDates converts loaded records (use it in onLoad),
// parseFormDates converts them back before saving (use it in onSubmit).
// date fields expect pure dates (UTC midnight) and show the UTC day; show timestamps in datetime fields.
export function formatFormDates(event) {
  formatDates(event.owner.fields, event.detail.data?.record)
}

export function parseFormDates(event) {
  const record = event.detail.postData?.record
  const pad = n => String(n).padStart(2, '0')
  for (const f of event.owner.fields) {
    const value = record?.[f.field]
    const d = value && (f.type == 'date' ? w2utils.isDate(value, dateFormatOf(f), true)
      : f.type == 'datetime' ? w2utils.isDateTime(value, dateFormatOf(f), true) : null)
    if (d instanceof Date) {
      record[f.field] = f.type == 'date' ? `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}` : d.toISOString()
    }
  }
}

function formatDates(fields, record) {
  for (const f of fields) {
    const value = record?.[f.field]
    // only RFC 3339 values from the server are converted, text already in the user's format is left alone
    if (typeof value != 'string' || !/^\d{4}-\d\d-\d\dT/.test(value)) {
      continue
    }
    const d = new Date(value)
    if (f.type == 'date') {
      record[f.field] = w2utils.formatDate(new Date(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate()), dateFormatOf(f))
    } else if (f.type == 'datetime') {
      record[f.field] = w2utils.formatDateTime(d, dateFormatOf(f))
    }
  }
}

function dateFormatOf(field) {
  return field.options?.format || (field.type == 'date' ? w2utils.settings.dateFormat : w2utils.settings.datetimeFormat)
}

export function bindChildGrid(grid, key, child = null) {
  grid.childBinding = { key: key, child: child }
  setParentID(grid, 0)
  grid.toolbar.disable('w2ui-add')
  return grid
}

export async function reloadChildGridFromSelection(grid, event) {
  await event.complete
  const selection = event.owner.getSelection()
  await reloadChildGrid(grid, selection.length == 1 ? selection[0] : 0)
}

export async function reloadChildGrid(grid, parentID) {
  setParentID(grid, parentID)

  if (parentID) {
    grid.toolbar.enable('w2ui-add')
    await grid.reload()
  } else {
    grid.toolbar.disable('w2ui-add')
    grid.clear()
  }

  const { child } = grid.childBinding
  if (child) {
    await reloadChildGrid(child, 0)
  }
}

export function parentIDOf(grid) {
  const { key } = grid.childBinding
  return key.search
    ? grid.searchData.find(x => x.field == key.search)?.value ?? 0
    : grid.routeData[key.route]
}

function setParentID(grid, parentID) {
  const { key } = grid.childBinding
  if (key.search) {
    grid.searchData = [{ field: key.search, operator: 'is', value: parentID }]
  } else {
    grid.routeData[key.route] = parentID
  }
}

export class TabManager {
  constructor(tabs) {
    this.tabs = tabs
  }

  GetTabs() {
    return this.tabs
  }

  OpenTab(opts = {}) {
    const { id, name, closable = true, createWidget } = opts

    if (this.tabs.lock) {
      return null
    }

    let tab = this.tabs.get(id)
    if (!tab) {
      if (typeof createWidget !== 'function') {
        return null
      }

      this.tabs.add({
        id: id,
        text: this.#text(name),
        closable: closable,
        component: createWidget(id),
      })

      this.tabs.refresh()
      tab = this.tabs.get(id)
    }

    this.tabs.click(id)
    return tab
  }

  CloseTab(id) {
    if (this.tabs.get(id)) {
      this.tabs.clickClose(id)
    }
  }

  RenameTab(id, name) {
    const tab = this.tabs.get(id)
    if (!tab) {
      return
    }

    tab.text = this.#text(name)
    this.tabs.refresh()
  }

  OnClick(event) {
    const selector = this.#panelSelector()
    const boxSelector = this.#boxSelector(event.detail.tab.id)
    const tabEl = query(boxSelector)

    query(`${selector} > div`).hide()

    if (tabEl.length) {
      tabEl.show()
    } else {
      query(selector).append(`<div id="${w2utils.encodeTags(this.#boxID(event.detail.tab.id))}" style="height: 100%;"></div>`)
      event.detail.tab.component.render(boxSelector)
    }
  }

  OnClose(event) {
    if (event.owner.lock) {
      event.preventDefault()
      return
    }

    event.owner.lock = true
    event.onComplete = () => {
      event.owner.lock = false
    }

    // onClose runs before the tab leaves the list
    const closedTabID = event.target
    const closedIndex = event.owner.tabs.findIndex(tab => tab.id == closedTabID)
    const nextTab = event.owner.tabs.at(closedIndex + 1)
    const prevTab = event.owner.tabs.at(closedIndex - 1)

    query(this.#boxSelector(closedTabID)).remove()
    event.detail.tab.component?.destroy?.()

    if (closedTabID != event.owner.active) {
      return
    } else if (nextTab && nextTab.id != closedTabID) {
      event.owner.click(nextTab.id)
    } else if (prevTab && prevTab.id != closedTabID) {
      event.owner.click(prevTab.id)
    }
  }

  // tab ids are prefixed and escaped, so ids like "42" or "item.5" form valid selectors and never clash with page ids
  #boxID(tabID) {
    return `${this.tabs.name}_box_${tabID}`
  }

  #boxSelector(tabID) {
    return '#' + w2utils.escapeId(this.#boxID(tabID))
  }

  #panelSelector() {
    const name = this.tabs.name.replace(/_tabs$/, '')
    const cut = name.lastIndexOf('_')
    return `#layout_${name.slice(0, cut)}_panel_${name.slice(cut + 1)} > .w2ui-panel-content`
  }

  #text(name) {
    // cut before escaping, so an entity like &amp; is never cut in half
    const text = String(name ?? '')
    return w2utils.encodeTags(text.length > 32 ? text.slice(0, 32) + '...' : text)
  }
}

