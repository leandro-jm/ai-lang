"use strict"

const $ = selector => document.querySelector(selector)
const modal = $("#modal")
const sessionKey = "oncall-session"
const login = $("#login")
const table = $("#tickets")
const labels = {}
let session, config, noticeTimer
let items = [], filter = "", lastSync = 0, requestId = 0, detailId = 0
let busy = false, dirty = false

// Insert all service responses into the DOM as plain text, including ticket history.
function node(tag, className, ...children) {
  const element = document.createElement(tag)
  if (className) element.className = className
  element.append(...children)
  return element
}

function icon(name) {
  const ns = "http://www.w3.org/2000/svg"
  const svg = document.createElementNS(ns, "svg")
  const use = document.createElementNS(ns, "use")
  svg.setAttribute("aria-hidden", "true")
  use.setAttribute("href", "#i-" + name)
  svg.append(use)
  return svg
}

function button(label, onClick, className = "", id = "", symbol = "") {
  const control = node("button", className)
  control.type = "button"
  if (id) control.id = id
  if (symbol) control.append(icon(symbol))
  control.append(label)
  control.addEventListener("click", onClick)
  return control
}

function message(element, text, action) {
  element.hidden = !text
  element.replaceChildren(text || "")
  if (action) element.append(action)
}

function notify(text) {
  clearTimeout(noticeTimer)
  $("#notice").textContent = text
  noticeTimer = setTimeout(() => $("#notice").textContent = "", 4000)
}

function remember(next) {
  session = next
  try {
    if (session) sessionStorage.setItem(sessionKey, JSON.stringify(session))
    else sessionStorage.removeItem(sessionKey)
  } catch { /* Keep the session in memory if the browser blocks storage. */ }
}

const errors = {
  invalid: "Check the information you entered.",
  forbidden: "Your account can only view tickets.",
  unauthorized: "Incorrect username or password.",
  conflict: "Someone else updated this ticket. Review the latest version before editing it again.",
  not_found: "This ticket is no longer available. Refresh the list.",
  too_large: "Your text is too long. Shorten it and try again."
}

async function api(path, method = "GET", body) {
  const headers = { Accept: "application/json" }
  const current = session
  if (body) headers["Content-Type"] = "application/json"
  if (current) headers.Authorization = "Bearer " + current.token
  let response, data
  try {
    response = await fetch("/api/" + path, {
      method, headers, body: JSON.stringify(body), cache: "no-store",
      signal: AbortSignal.timeout(15000)
    })
    data = await response.json()
  } catch {
    throw new Error("The server didn’t respond. Check your connection and refresh the list.")
  }
  if (response.status === 401 && current && session === current) {
    signOut("Your session expired. Sign in again.")
  }
  if (!response.ok) {
    const error = new Error(errors[data.error] || "The server couldn’t complete your request. Try again.")
    error.code = data.error
    throw error
  }
  return data
}

function signOut(reason = "") {
  remember(null)
  requestId++
  closeModal()
  items = []
  config = null
  lastSync = 0
  table.replaceChildren()
  $("#stats").replaceChildren()
  $("#count").textContent = ""
  $("#sync").textContent = ""
  $("#filters").hidden = true
  $("#desk").hidden = true
  $("#access").hidden = false
  $("#new-ticket").hidden = true
  $("#notice").textContent = ""
  $("#refresh").disabled = false
  $("#logout").disabled = false
  $("#sort").value = "recent"
  resetFilters()
  message($("#load-error"), "")
  message($("#login-error"), reason)
  login.reset()
  reveal(false)
  $("#user").focus()
}

async function authenticate(user, password, demo = false) {
  if (login.hasAttribute("aria-busy")) return
  const controls = $("#access").querySelectorAll("button, input")
  login.setAttribute("aria-busy", "true")
  controls.forEach(control => control.disabled = true)
  message($("#login-error"), "")
  try {
    remember(await api("login", "POST", { user, password }))
    login.reset()
    openDesk()
  } catch (error) {
    const changed = demo && error.code === "unauthorized"
    message($("#login-error"), changed ? "Demo accounts are unavailable. Sign in with your password." : error.message)
  } finally {
    controls.forEach(control => control.disabled = false)
    login.removeAttribute("aria-busy")
    if (!session) $("#user").focus()
  }
}

function reveal(visible) {
  $("#password").type = visible ? "text" : "password"
  $("#reveal").setAttribute("aria-label", visible ? "Hide password" : "Show password")
  $("#reveal").replaceChildren(icon(visible ? "hidden" : "eye"))
}

login.addEventListener("submit", event => {
  event.preventDefault()
  authenticate($("#user").value.trim(), $("#password").value)
})
$("#reveal").onclick = () => reveal($("#password").type === "password")
$("#demo-admin").onclick = () => authenticate("admin", "oncall-admin", true)
$("#demo-viewer").onclick = () => authenticate("viewer", "oncall-viewer", true)
$("#logout").onclick = async () => {
  $("#logout").disabled = true
  const current = session
  let warning = ""
  try { await api("logout", "POST", {}) }
  catch { warning = "You’ve signed out on this device. The server didn’t confirm that your session ended." }
  if (current === session) signOut(warning)
}

function openDesk() {
  $("#access").hidden = true
  $("#desk").hidden = false
  const admin = session.user === "admin"
  $("#role").replaceChildren(icon(admin ? "admin" : "eye"), admin ? "Administrator" : "Viewer")
  refresh()
}

function configure(data) {
  config = data
  $("#brand").textContent = config.name
  const filters = [...config.statuses, { value: "urgent", label: "Urgent" }]
  for (const field of config.fields) labels[field.key] = field.label
  for (const item of [...filters, ...config.priorities]) labels[item.value] = item.label
  $("#labels").replaceChildren(...["Ticket", "Status", "Priority", labels.owner, "Last updated"]
    .map(label => node("span", "", label)))
  $("#priority-filter").replaceChildren(new Option("All priorities", ""),
    ...config.priorities.map(option => new Option(option.label + " priority", option.value)))
  $("#rule").textContent = "Unresolved tickets are urgent if they have high priority or have been open for at least "
    + config.urgentMinutes + (config.urgentMinutes === 1 ? " minute." : " minutes.")
  $("#stats").replaceChildren(...filters.map(({ value, label }) => {
    const control = button("", () => {
      filter = filter === value ? "" : value
      render()
    }, value, "", value)
    control.dataset.filter = value
    control.append(node("span", "", label), node("strong", "", "–"))
    control.setAttribute("aria-pressed", "false")
    if (value === "urgent") control.title = $("#rule").textContent
    return control
  }))
  $("#new-ticket").hidden = session.user !== "admin"
}

async function refresh() {
  if (!session) return
  const request = ++requestId
  $("#refresh").disabled = true
  message($("#load-error"), "")
  if (!lastSync) table.replaceChildren(node("p", "empty", "Loading tickets…"))
  try {
    if (!config) {
      const data = await api("config")
      if (request !== requestId) return
      configure(data)
    }
    const result = await api("tickets")
    if (request !== requestId) return
    items = result.items
    lastSync = Date.now()
    $("#sync").textContent = "Updated at " + clock(lastSync / 1000)
    render()
  } catch (error) {
    if (request !== requestId) return
    if (!lastSync) table.replaceChildren()
    message($("#load-error"), error.message, button("Try again", refresh, "plain"))
  } finally {
    if (request === requestId) $("#refresh").disabled = false
  }
}

const clock = seconds => new Date(seconds * 1000).toLocaleTimeString("en-US", { hour: "2-digit", minute: "2-digit" })
const fullDate = seconds => new Date(seconds * 1000).toLocaleDateString("en-US") + " at " + clock(seconds)
const fold = text => text.normalize("NFD").replace(/\p{M}/gu, "").toLocaleLowerCase("en-US")
const number = id => "#" + String(id).padStart(3, "0")
const newest = (a, b) => b.updated_at - a.updated_at || b.id - a.id
const order = {
  recent: newest,
  old: (a, b) => newest(b, a),
  urgent: (a, b) => Number(b.urgent) - Number(a.urgent) || newest(a, b),
  title: (a, b) => a.title.localeCompare(b.title, "en-US") || newest(a, b)
}

function shortDate(seconds) {
  const date = new Date(seconds * 1000)
  const day = date.toDateString() === new Date().toDateString() ? "Today"
    : date.toLocaleDateString("en-US", { day: "2-digit", month: "2-digit" })
  const time = node("time", "date", day + ", " + clock(seconds))
  time.dateTime = date.toISOString()
  time.title = fullDate(seconds)
  return time
}

function owner(name) {
  if (!name) return node("span", "unassigned", "Unassigned")
  const words = name.split(/\s+/)
  const initials = [...words[0]][0] + (words.length > 1 ? [...words.at(-1)][0] : "")
  const avatar = node("span", "avatar c" + name.codePointAt(0) % 4, initials.toUpperCase())
  avatar.setAttribute("aria-hidden", "true")
  return node("span", "owner", avatar, node("span", "", name))
}

function statusTag(item) {
  return node("span", "pill " + item.status, labels[item.status])
}

function priority(item) {
  const tag = node("span", "priority " + item.priority, icon(item.priority), labels[item.priority])
  const group = node("span", "priority-group", tag)
  if (item.urgent) {
    const alert = node("span", "alert-tag", "Urgent")
    alert.title = $("#rule").textContent
    group.append(alert)
  }
  return group
}

function ticketRow(item) {
  const row = button("", () => showTicket(item.id), "row ticket")
  row.dataset.id = item.id
  const site = node("span", "location", node("span", "number", number(item.id)), icon("pin"), node("span", "", item.site))
  const heading = node("span", "record", node("strong", "", item.title), site)
  row.append(heading, statusTag(item), priority(item), owner(item.owner), shortDate(item.updated_at), icon("right"))
  return row
}

function render() {
  if (!config) return
  const matches = (item, key) => key === "urgent" ? item.urgent : item.status === key
  for (const control of $("#stats").children) {
    const key = control.dataset.filter
    control.setAttribute("aria-pressed", String(key === filter))
    control.querySelector("strong").textContent = items.filter(item => matches(item, key)).length
  }
  const term = fold($("#search").value.trim())
  const level = $("#priority-filter").value
  const visible = items.filter(item => {
    if ((filter && !matches(item, filter)) || (level && item.priority !== level)) return false
    if (term.startsWith("#") && /^#\d+$/.test(term)) return item.id === Number(term.slice(1))
    return !term || fold([number(item.id), item.title, item.site, item.owner, item.description].join(" ")).includes(term)
  }).sort(order[$("#sort").value])
  const selected = [labels[filter], level && labels[level] + " priority", term && "Search active"].filter(Boolean)
  $("#filters").hidden = !selected.length
  $("#selection").textContent = selected.join(" · ") + (filter === "urgent" ? " — " + $("#rule").textContent : "")
  $("#count").textContent = (selected.length ? visible.length + " of " : "") + items.length + (items.length === 1 ? " ticket" : " tickets")
  const focusId = document.activeElement?.dataset.id
  if (visible.length) table.replaceChildren(...visible.map(ticketRow))
  else table.replaceChildren(node("div", "empty", icon("empty"), items.length ? "No tickets match your filters." : "No tickets yet."))
  if (focusId) table.querySelector('[data-id="' + focusId + '"]')?.focus({ preventScroll: true })
}

function resetFilters() {
  filter = ""
  $("#search").value = ""
  $("#priority-filter").value = ""
  render()
}

$("#search").oninput = render
$("#priority-filter").onchange = render
$("#sort").onchange = render
$("#clear").onclick = resetFilters
$("#refresh").onclick = refresh
$("#new-ticket").onclick = () => showEditor()

// Keep focus in one dialog when users view a ticket, edit it, or check its history.
function setBusy(active) {
  busy = active
  modal.querySelectorAll("button, input, select, textarea").forEach(control => control.disabled = active)
}

function closeModal() {
  detailId++
  dirty = false
  setBusy(false)
  modal.close()
  $("#content").replaceChildren()
  $("#actions").replaceChildren()
}

function discard() {
  return !dirty || window.confirm("Discard unsaved changes?")
}

function dismiss() {
  if (!busy && discard()) closeModal()
}
$("#close").onclick = dismiss
modal.addEventListener("cancel", event => {
  event.preventDefault()
  dismiss()
})

function display(title, content, ...actions) {
  dirty = false
  message($("#dialog-error"), "")
  $("#dialog-title").textContent = title
  $("#content").replaceChildren(content)
  $("#actions").replaceChildren(...actions)
  $("#actions").hidden = !actions.length
  if (!modal.open) modal.showModal()
  $(".dialog-body").scrollTop = 0
  $("#close").focus({ preventScroll: true })
}

function facts(rows) {
  const list = node("dl", "facts")
  for (const [name, value] of rows) {
    list.append(node("div", "", node("dt", "", name), node("dd", "", value || "—")))
  }
  return list
}

function historyEntry(entry, previous) {
  const action = { create: "Opened", update: "Edited", archive: "Archived" }[entry.action]
  const snapshot = [["Status", labels[entry.status]], ["Priority", labels[entry.priority]],
    ...config.fields.map(({ label, key }) => [label, entry[key]])]
  const changed = []
  if (previous) {
    if (entry.status !== previous.status) changed.push(labels[previous.status] + " → " + labels[entry.status])
    if (entry.priority !== previous.priority) changed.push(labels[entry.priority] + " priority")
    for (const { label, key } of config.fields) {
      if (entry[key] !== previous[key]) changed.push(label)
    }
  }
  const info = node("span", "history-entry", node("strong", "", action + " · " + entry.actor),
    node("span", "", fullDate(entry.at)))
  const summary = node("summary", "", info, node("span", "changes",
    "Version " + entry.version + (changed.length ? " · " + changed.join(" · ") : "")))
  return node("details", "", summary, facts(snapshot))
}

function showDetails(data) {
  const { ticket, history } = data
  const header = node("div", "detail", node("h3", "", ticket.title),
    node("p", "location", icon("pin"), ticket.site),
    node("div", "tags", statusTag(ticket), priority(ticket)))
  const content = node("div", "", header,
    facts([[labels.owner, ticket.owner || "Unassigned"], ["Opened", fullDate(ticket.created_at)]]),
    node("p", "description", ticket.description || "No description."),
    node("h3", "history-title", "History"),
    ...history.map((entry, index) => historyEntry(entry, history[index + 1])))
  const actions = session.user === "admin" ? [
    button("Archive", () => confirmArchive(data), "plain danger", "archive", "archive"),
    button("Edit ticket", () => showEditor(data), "primary", "edit", "edit")
  ] : [button("Close", closeModal)]
  display("Ticket " + number(ticket.id), content, ...actions)
}

async function showTicket(id) {
  const request = ++detailId
  display("Ticket " + number(id), node("p", "", "Loading…"))
  try {
    const data = await api("tickets/" + id)
    if (request === detailId) showDetails(data)
  } catch (error) {
    if (request !== detailId) return
    const retry = error.code === "not_found" ? button("Refresh list", () => { closeModal(); refresh() })
      : button("Try again", () => showTicket(id))
    display("Ticket " + number(id), node("p", "error", error.message), retry)
  }
}

function fieldControl(field, value) {
  const control = node(field.key === "description" ? "textarea" : "input")
  if (field.key === "description") control.rows = 4
  control.id = "field-" + field.key
  control.name = field.key
  control.value = value || ""
  control.required = field.required
  const label = node("label", "", field.label + (field.required ? " *" : ""))
  label.htmlFor = control.id
  const counter = node("span", "limit")
  const group = node("div", "field " + field.key + "-input", node("div", "dialog-label", label, counter), control)

  // maxlength counts UTF-16 code units. The API counts Unicode code points after trimming.
  function validate() {
    const text = control.value.trim()
    const length = [...text].length
    const tooLong = length > field.max
    const error = field.required && !text ? "Fill out this field."
      : tooLong ? "Use no more than " + field.max + (field.max === 1 ? " character." : " characters.")
      : text.includes("\0") ? "Remove the null character." : ""
    control.setCustomValidity(error)
    counter.textContent = length + " / " + field.max
    counter.classList.toggle("danger", tooLong)
    counter.hidden = field.key !== "description" && length < field.max * .8
  }
  control.oninput = validate
  validate()
  return group
}

function optionControl(name, label, options, value) {
  const select = node("select")
  select.id = "field-" + name
  select.name = name
  for (const option of options) select.add(new Option(option.label, option.value))
  select.value = value
  const caption = node("label", "", label)
  caption.htmlFor = select.id
  return node("div", "field " + name + "-input", caption, select)
}

function showEditor(data) {
  if (session.user !== "admin") return
  const ticket = data?.ticket
  const form = node("form")
  form.id = "editor"
  const description = config.fields.find(field => field.key === "description")
  for (const field of config.fields) {
    if (field !== description) form.append(fieldControl(field, ticket?.[field.key]))
  }
  form.append(optionControl("priority", "Priority", config.priorities, ticket?.priority || "normal"))
  if (ticket) form.append(optionControl("status", "Status", config.statuses, ticket.status))
  if (description) form.append(fieldControl(description, ticket?.description))
  form.append(node("p", "hint", "* Required field"))
  form.oninput = () => dirty = true
  form.onsubmit = event => {
    event.preventDefault()
    const payload = {}
    for (const [name, value] of new FormData(form)) payload[name] = value.trim()
    if (ticket) payload.version = ticket.version
    mutate(ticket ? "PUT" : "POST", ticket?.id, payload)
  }
  const save = node("button", "primary", ticket ? "Save changes" : "Create ticket")
  save.id = "save"
  save.type = "submit"
  save.setAttribute("form", "editor")
  const cancel = button("Cancel", () => {
    if (discard()) ticket ? showDetails(data) : closeModal()
  })
  display(ticket ? "Edit ticket " + number(ticket.id) : "New ticket", form, cancel, save)
  form.elements.namedItem("title").focus()
}

function confirmArchive(data) {
  const item = data.ticket
  display("Archive ticket " + number(item.id) + "?",
    node("div", "confirm", node("strong", "", item.title),
      node("p", "", "This will remove the ticket and its history from the list. You can’t undo this from the dashboard.")),
    button("Cancel", () => showDetails(data)),
    button("Archive ticket", () => mutate("DELETE", item.id, { version: item.version }), "danger-fill", "confirm-archive"))
}

async function mutate(method, id, payload) {
  if (busy || session?.user !== "admin") return
  const current = session
  setBusy(true)
  message($("#dialog-error"), "")
  try {
    const result = await api(id ? "tickets/" + id : "tickets", method, payload)
    if (current !== session) return
    closeModal()
    const action = { POST: "created", PUT: "updated", DELETE: "archived" }[method]
    notify("Ticket " + number(id || result.ticket.id) + " " + action + ".")
    items = items.filter(item => item.id !== id)
    if (result.ticket) items.push(result.ticket)
    if (method === "POST") {
      $("#sort").value = "recent"
      resetFilters()
    } else render()
    refresh()
  } catch (error) {
    if (current !== session) return
    let retry
    if (error.code === "conflict") {
      retry = button("View latest version", () => { if (discard()) showTicket(id) }, "plain")
    } else if (error.code === "not_found") {
      retry = button("Refresh list", () => { if (discard()) { closeModal(); refresh() } }, "plain")
    }
    message($("#dialog-error"), error.message, retry)
    $(".dialog-body").scrollTop = 0
  } finally {
    if (current === session) setBusy(false)
  }
}

function refreshIfStale() {
  if (session && !modal.open && !document.hidden && !$("#refresh").disabled && Date.now() - lastSync >= 60000) refresh()
}
setInterval(refreshIfStale, 60000)
document.addEventListener("visibilitychange", refreshIfStale)
try {
  const saved = JSON.parse(sessionStorage.getItem(sessionKey))
  if (saved?.token && ["admin", "viewer"].includes(saved.user)) session = saved
} catch { /* The sign-in form remains available. */ }
if (session) openDesk()
