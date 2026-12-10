import { w2form, w2grid, w2layout, w2popup, w2sidebar, w2utils } from './w2ui.es6.min.js'
import * as helpers from './w2ui.helpers.js'

const sqlQueryStorageKey = 'w2ui-sql-explorer-query'
const vimModeStorageKey = 'w2ui-sql-explorer-vim-mode'
const rowLimitStorageKey = 'w2ui-sql-explorer-row-limit'
const historyLimit = 10
// Bitwarden, 1Password and LastPass skip inputs with these attributes, autocomplete="off" does not stop them
const ignoredByPasswordManagers = ['data-bwignore', 'data-1p-ignore', 'data-lpignore']
const historyMaxChars = 50000

export function openLocalePopup() {
  const form = new w2form({
    name: `w2localeForm`,
    fields: [
      {
        field: 'week',
        type: 'text',
        html: {
          label: 'Week Starts',
          attr: 'style="width:100%;" placeholder="S"',
          span: 5,
        },
      },
      {
        field: 'date',
        type: 'text',
        html: {
          label: 'Date Format',
          attr: 'style="width:100%;" placeholder="yyyy-MM-dd"',
          span: 5,
        },
      },
      {
        field: 'datetime',
        type: 'text',
        html: {
          label: 'Datetime Format',
          attr: 'style="width:100%;" placeholder="yyyy-mm-dd|hh24:mi:ss"',
          span: 5,
        },
      },
      {
        field: 'time',
        type: 'text',
        html: {
          label: 'Time Format',
          attr: 'style="width:100%;" placeholder="hh24:mi:ss"',
          span: 5,
        },
      },
    ],
    record: {
      week: helpers.getStorageItem(helpers.localeWeekStartsStorageKey),
      date: helpers.getStorageItem(helpers.localeDateFormatStorageKey),
      datetime: helpers.getStorageItem(helpers.localeDatetimeFormatStorageKey),
      time: helpers.getStorageItem(helpers.localeTimeFormatStorageKey),
    },
    actions: {
      Save() {
        try {
          for (const [key, value] of [
            [helpers.localeWeekStartsStorageKey, this.record.week],
            [helpers.localeDateFormatStorageKey, this.record.date],
            [helpers.localeDatetimeFormatStorageKey, this.record.datetime],
            [helpers.localeTimeFormatStorageKey, this.record.time],
          ]) {
            if (value) {
              localStorage.setItem(key, value)
            } else {
              localStorage.removeItem(key)
            }
          }
          helpers.w2initLocale()
        } catch (_err) { }
        w2popup.close()
      },
      Cancel() { w2popup.close() },
    },
  })

  w2popup.open({
    title: 'Locale Settings',
    body: '<div id="w2locale-form" style="width: 100%; height: 100%;"></div>',
    width: 400, height: 300, showMax: false, resizable: false,
  })
    .then(() => form.render('#w2locale-form'))
    .close(() => form.destroy())
}

export function createSqlExplorerLayout(opts = {}) {
  const { url, darkTheme = 'dracula', initialQuery = '' } = opts

  const uid = `sql-explorer-${Date.now()}`
  const searchID = `${uid}-search`
  const editorID = `${uid}-editor`

  let abortController = null
  let isRunning = false
  let editor = null
  let stopWatchingTheme = null

  const grid = new w2grid({
    name: `${uid}-grid`,
    selectType: 'cell',
    recordHeight: 28,
    disableCVS: true,
    show: {
      footer: true,
      toolbar: false,
      lineNumbers: true,
    },
    onDelete: function(event) {
      event.preventDefault()
    },
  })

  const sidebar = new w2sidebar({
    name: `${uid}-sidebar`,
    levelPadding: 8,
    topHTML: `<div style="margin-top:2px;padding:3px 5px;height:36px;"><input id="${searchID}" class="w2ui-input" style="width:100%;" placeholder="Search..." autocomplete="off"></div>`,
    onContextMenu: function(event) {
      const isTableNode = event.object?.query != null
      this.menu = isTableNode ? [{
        id: 'select-100-rows',
        text: 'Select Top 100 Rows',
        icon: 'fa fa-arrow-pointer',
      }] : []
    },
    onMenuClick: async function(event) {
      if (event.detail.item?.id == 'select-100-rows') {
        const node = this.get(event.target)
        const query = node.query
        editor.setValue(query)
        editor.focus()
        await executeQuery(query)
      }
    },
    onRender: async function(event) {
      await event.complete
      const search = helpers.registerSidebarSearch(sidebar)
      const el = document.getElementById(searchID)
      el.addEventListener('keyup', e => search(e.target.value))
      // password managers put their autofill menu on the search box, and on the hidden input that
      // w2sidebar focuses on every click to catch arrow keys, in the corner of the sidebar
      for (const input of [el, document.getElementById(`sidebar_${sidebar.name}_focus`)]) {
        for (const name of ignoredByPasswordManagers) {
          input?.setAttribute(name, 'true')
        }
      }
    }
  })

  // the last executed queries, newest first; older versions saved one query as a plain string
  function getHistory() {
    let saved = null
    try {
      saved = localStorage.getItem(sqlQueryStorageKey)
      const history = JSON.parse(saved)
      if (Array.isArray(history)) {
        return history
      }
    } catch (_err) { }
    return saved ? [saved] : []
  }

  function addToHistory(query) {
    // a huge pasted query would fill localStorage, so it is not kept
    if (!query.trim() || query.length > historyMaxChars) {
      return
    }
    const history = [query, ...getHistory().filter(x => x.trim() != query.trim())].slice(0, historyLimit)
    try {
      localStorage.setItem(sqlQueryStorageKey, JSON.stringify(history))
    } catch (_err) { }
    editorLayout.get('main').toolbar.set('history', historyMenu(history))
  }

  function historyMenu(history) {
    const items = history.map((query, i) => {
      // the query on one line, cut before escaping, so an entity like &amp; is never cut in half
      const text = query.trim().replace(/\s+/g, ' ')
      return { id: String(i), text: w2utils.encodeTags(text.length > 60 ? text.slice(0, 60) + '...' : text), query }
    })
    return { items, disabled: items.length == 0 }
  }

  function isVimModeEnabled() {
    try {
      return localStorage.getItem(vimModeStorageKey) == 'true'
    }
    catch (_err) {
      return false
    }
  }

  function setVimMode(enabled) {
    editor?.setOption('keyMap', enabled ? 'vim' : 'default')
    try {
      localStorage.setItem(vimModeStorageKey, enabled ? 'true' : 'false')
    }
    catch (_err) {
    }
  }

  // ids are the request "limit" values; -1 means no row limit (the server still caps results at 50 MB)
  const rowLimits = [
    { id: '500', text: '500 rows' },
    { id: '1000', text: '1,000 rows' },
    { id: '10000', text: '10,000 rows' },
    { id: '-1', text: 'Unlimited' },
  ]

  function getRowLimit() {
    try {
      const saved = localStorage.getItem(rowLimitStorageKey)
      if (rowLimits.some(x => x.id == saved)) {
        return saved
      }
    }
    catch (_err) { }
    return '10000'
  }

  const hiddenColumnLabels = {
    1: 'HIDDEN',
    2: 'GENERATED VIRTUAL',
    3: 'GENERATED STORED',
  }

  const hiddenColumnIcons = {
    1: 'fa fa-eye-slash',
    2: 'fa fa-calculator',
    3: 'fa fa-calculator',
  }

  function buildSelectRowsQuery(dbName, dbTable, dbColumns) {
    const quote = value => `"${String(value).replaceAll('"', '""')}"`
    const database = quote(dbName)
    const table = quote(dbTable)
    // virtual table hidden columns are skipped, same as SELECT *
    const columns = dbColumns
      .filter(col => col.hidden !== 1)
      .map(col => `\t${quote(col.name)}`)
      .join(',\n')
    return `SELECT\n${columns || '\t*'}\nFROM ${database}.${table}\nLIMIT 100;`
  }

  function buildColumnText(col) {
    const details = [col.type, col.notnull ? 'NOT NULL' : undefined, hiddenColumnLabels[col.hidden]].filter(Boolean)
    return details.length > 0 ? `${col.name} (${details.join(', ')})` : col.name
  }

  function setSchemaSidebar(schema) {
    const icons = {
      tables: 'fa fa-table-list',
      views: 'fa fa-eye',
      virtual: 'fa fa-cubes',
      shadow: 'fa fa-layer-group',
    }
    sidebar.nodes = schema.databases.map((db, dbIndex) => ({
      id: `db-${dbIndex}`,
      text: w2utils.encodeTags(db.name),
      icon: 'fa fa-database',
      expanded: true,
      nodes: Object.entries(db)
        .filter(([key, value]) => key !== 'name' && Array.isArray(value) && value.length > 0)
        .map(([type, objects]) => ({
          id: `db-${dbIndex}-${type}`,
          text: type,
          icon: icons[type] ?? 'fa fa-folder',
          expanded: true,
          nodes: objects.map((object, objectIndex) => ({
            id: `db-${dbIndex}-${type}-${objectIndex}`,
            text: w2utils.encodeTags(object.name),
            icon: 'fa fa-table',
            expanded: false,
            query: buildSelectRowsQuery(db.name, object.name, object.columns),
            nodes: object.columns.map((col, colIndex) => ({
              id: `db-${dbIndex}-${type}-${objectIndex}-col-${colIndex}`,
              text: w2utils.encodeTags(buildColumnText(col)),
              icon: col.pk ? 'fa fa-key' : hiddenColumnIcons[col.hidden] ?? 'fa',
            })),
          })),
        })),
    }))
    sidebar.refresh()
  }

  function setSchemaAutocomplete(schema) {
    const tables = {}
    schema.databases.forEach(db => {
      db.tables.forEach(table => {
        if (!tables[table.name]) {
          tables[table.name] = []
        }
        table.columns.forEach(col => {
          if (!tables[table.name].includes(col.name)) {
            tables[table.name].push(col.name)
          }
        })
      })
    })
    editor.setOption('hintOptions', { tables })
  }

  async function executeQuery(queryOverride = null) {
    if (isRunning) {
      return
    }

    isRunning = true
    abortController = new AbortController()

    const toolbar = editorLayout.get('main').toolbar
    toolbar.disable('run')
    toolbar.enable('cancel')

    const query = queryOverride ?? (editor.getSelection() || editor.getValue())
    const limit = toolbar.get('limit').selected
    addToHistory(query)

    try {
      const startTime = performance.now()
      const result = await helpers.w2fetch({
        owner: grid,
        lock: 'Executing...',
        url: url,
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ query, limit: Number(limit) }),
        signal: abortController.signal,
      })
      if (result) {
        grid.lock({ spinner: true, msg: 'Processing...' })
        // fields are column indexes, because column names can repeat or contain dots
        grid.columns = result.columns
          .map((col, i) => ({ field: `c${i}`, text: w2utils.encodeTags(col), render: 'nullable', min: 80, sortable: true, editable: {} }))
        grid.records = result.records.map((row, i) => ({
          recid: i + 1,
          ...Object.fromEntries(row.map((value, j) => [`c${j}`, value])),
        }))
        grid.total = result.total
        grid.sortData = []
        // grid.refresh()
        grid.reset()
        grid.selectNone()
        grid.columnAutoSize()
        grid.unlock()
      }
      const elapsed = ((performance.now() - startTime) / 1000).toFixed(3)
      const outcome = result ? 'Executed' : abortController.signal.aborted ? 'Cancelled' : 'Failed'
      let rows = ''
      if (result?.truncated) {
        rows = `, first ${w2utils.formatNumber(result.total, 0, true)} rows`
        rows += result.truncated == 'size' ? ' (50 MB limit)' : ''
      }
      grid.status(`Query ${outcome} ${elapsed} seconds${rows}`)
    }
    finally {
      isRunning = false
      abortController = null
      toolbar.enable('run')
      toolbar.disable('cancel')
    }
  }

  const editorLayout = new w2layout({
    name: `${uid}-editor-layout`,
    panels: [
      {
        type: 'left',
        size: 250,
        html: sidebar,
      },
      {
        type: 'main',
        toolbar: {
          // menu items do not get their own onClick for a picked option, so the toolbar saves it
          onClick: async function(event) {
            // the query is kept in the item, because another explorer may have changed the stored history since
            if (String(event.target).startsWith('history:')) {
              editor.setValue(event.detail.subItem.query)
            }
            if (String(event.target).startsWith('limit:')) {
              await event.complete
              try {
                localStorage.setItem(rowLimitStorageKey, this.get('limit').selected)
              } catch (_err) { }
            }
          },
          items: [
            {
              type: 'button',
              id: 'run',
              text: 'Run',
              tooltip: 'Shift-Enter executes selection or full query<br>Shift-Alt-Enter does the same and refreshes the sidebar schema',
              icon: 'fa fa-play',
              onClick: async function() {
                await executeQuery()
              },
            },
            {
              type: 'button',
              id: 'cancel',
              text: 'Cancel',
              tooltip: 'Shift-Esc cancels a running query',
              icon: 'fa fa-stop',
              disabled: true,
              onClick: function() {
                abortController?.abort('The query has been cancelled')
              },
            },
            { type: 'spacer' },
            {
              type: 'menu',
              id: 'history',
              text: 'History',
              icon: 'fa fa-clock-rotate-left',
              tooltip: `The last ${historyLimit} executed queries`,
              ...historyMenu(getHistory()),
            },
            {
              type: 'menu-radio',
              id: 'limit',
              icon: 'fa fa-list-ol',
              tooltip: 'Maximum rows to return',
              text(item) {
                return rowLimits.find(x => x.id == item.selected)?.text
              },
              selected: getRowLimit(),
              items: rowLimits,
            },
            {
              type: 'check',
              id: 'vim',
              text: 'Vim Mode',
              tooltip: 'Ctrl-` for maximum efficiency',
              icon: 'fa-brands fa-vim',
              checked: isVimModeEnabled(),
              onClick: async function(event) {
                await event.complete
                setVimMode(event.detail.item.checked)
              },
            },
          ],
        },
        // the second rule undoes a host page "* { ... }" reset: :not(svg *) gives specificity (0,0,1),
        // enough to beat "*" yet below the w2ui and CodeMirror class rules, so their styles still apply
        html: `<style>
          .CodeMirror-hints{ z-index: 9999 !important; }
          :where([name="${uid}-layout"], .CodeMirror-hints) :not(svg *) { margin: revert; padding: revert; box-sizing: revert; font-family: revert; }
        </style><div id="${editorID}" style="height:100%;"></div>`,
      },
    ],
    onRender: async function(event) {
      await event.complete
      editor = CodeMirror(document.getElementById(editorID), {
        lineNumbers: true,
        keyMap: isVimModeEnabled() ? 'vim' : 'default',
        mode: 'text/x-sql',
        theme: helpers.isDarkTheme() ? darkTheme : 'default',
        value: initialQuery,
        extraKeys: {
          "Ctrl-Space": cm => {
            CodeMirror.commands.autocomplete(cm, null, { completeSingle: false })
          },
          'Shift-Enter': async () => {
            await executeQuery()
          },
          'Shift-Alt-Enter': async () => {
            await executeQuery()
            document.getElementById(searchID).value = ''
            const schema = await helpers.w2fetch({ url: url, method: 'GET' })
            setSchemaSidebar(schema)
            setSchemaAutocomplete(schema)
          },
          'Shift-Esc': () => {
            abortController?.abort('The query has been cancelled')
          },
          'Ctrl-`': () => {
            const toolbar = editorLayout.get('main').toolbar
            toolbar.click('vim')
            toolbar.disable('vim')
            toolbar.enable('vim')
          }
        },
      })
      editor.save = () => executeQuery()
      // Esc also clears search highlights in vim normal mode, as in many vim configs;
      // a keydown listener keeps Esc cancelling pending commands, which Vim.map('<Esc>') would break
      editor.on('keydown', (cm, event) => {
        if (event.key == 'Escape' && cm.getOption('keyMap') == 'vim') {
          CodeMirror.Vim.handleEx(cm, 'nohlsearch')
        }
      })
      // keep 10 lines visible around the cursor, like scrolloff=10
      editor.setOption('cursorScrollMargin', editor.defaultTextHeight() * 10)
      // vim normal and visual modes number lines relative to the cursor line, which keeps its own number
      // (number + relativenumber); insert mode has its own 'vim-insert' keymap and shows plain numbers
      let numberedFrom = null
      const updateLineNumbers = cm => {
        const current = cm.getOption('keyMap') == 'vim' ? cm.getCursor().line + 1 : 0
        if (current === numberedFrom) {
          return // the formatter redraws the whole gutter, so set it only when the cursor line changes
        }
        numberedFrom = current
        cm.setOption('lineNumberFormatter', n => String(current && n != current ? Math.abs(n - current) : n))
      }
      editor.on('cursorActivity', updateLineNumbers)
      editor.on('optionChange', (cm, option) => option == 'keyMap' && updateLineNumbers(cm))
      updateLineNumbers(editor)
      // yanks and deletes without a named register also go to the system clipboard, like clipboard=unnamedplus;
      // the register controller is shared by all editors, so wrap it once
      // optional chaining keeps the explorer working on pages that do not load the vim keymap
      const registers = CodeMirror.Vim?.getRegisterController()
      if (registers && !registers.w2clipboard) {
        registers.w2clipboard = true
        const pushText = registers.pushText
        registers.pushText = function(name, ...args) {
          pushText.call(this, name, ...args)
          if (!name) {
            navigator.clipboard?.writeText(this.unnamedRegister.toString()).catch(() => {})
          }
        }
      }
      stopWatchingTheme = helpers.onDarkThemeChange(isDark => {
        editor.setOption('theme', isDark ? darkTheme : 'default')
      })
      editor.setSize('100%', '100%')
      const schema = await helpers.w2fetch({ url: url, method: 'GET' })
      setSchemaSidebar(schema)
      setSchemaAutocomplete(schema)
    }
  })

  return new w2layout({
    name: `${uid}-layout`,
    panels: [
      {
        type: 'top',
        size: '50%',
        resizable: true,
        html: editorLayout,
      },
      {
        type: 'main',
        html: grid,
      },
    ],
    onDestroy: function() {
      stopWatchingTheme?.()
      abortController?.abort()
      editorLayout.destroy()
      sidebar.destroy()
      grid.destroy()
    }
  })
}

