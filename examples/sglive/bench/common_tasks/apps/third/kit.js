// Every leaf that differs from the start, by its dotted path; lists are compared whole, a gone entry is null.
function difference(before, after, path = "", found = {}) {
  const isGroup = value => value !== null && typeof value === "object" && !Array.isArray(value);
  if (isGroup(before) && isGroup(after)) {
    for (const name of new Set([...Object.keys(before), ...Object.keys(after)])) {
      difference(before[name], after[name], path ? `${path}.${name}` : name, found);
    }
  } else if (JSON.stringify(before) !== JSON.stringify(after)) {
    found[path] = after === undefined ? null : after;
  }
  return found;
}

function track(state, read = () => state) {
  const start = structuredClone(read());
  window.appState = () => ({changed: difference(start, read())});
}

const find = id => document.getElementById(id);

function make(tag, properties = {}, ...children) {
  const element = Object.assign(document.createElement(tag), properties);
  element.append(...children);
  return element;
}

// Keeps state[name] equal to what the control shows, also while half typed.
function bind(control, state, name) {
  const property = control.type === "checkbox" ? "checked" : "value";
  control[property] = state[name];
  control.addEventListener("input", () => { state[name] = control[property]; });
}
