// A line is a heading (h2), a paragraph (p) or a list item (div).
const DOCUMENTS = {
  handbook: {lang: "en", title: "Volunteer Handbook", lines: [
    ["h2", "Food bank volunteer guide"], ["p", "Welcome to the Harbour Lane food bank."], ["h2", "Before your first shift"],
    ["div", "Sign in at the front desk."], ["div", "Shifts start on Tuesday at 9 a.m."], ["div", "Wear closed-toe shoes and bring a water bottle."]]},
  kyoto: {lang: "zh", title: "出行安排", lines: [
    ["h2", "第一天"], ["div", "上午抵达京都站。"], ["div", "中午先去旅馆寄存行李。"], ["div", "下午逛清水寺。"],
    ["h2", "第二天"], ["div", "上午去岚山竹林。"], ["div", "中午在渡月桥附近吃汤豆腐。"],
    ["h2", "第三天"], ["div", "上午返程。"]]},
  course: {lang: "en", title: "Astronomy Evenings", lines: [
    ["p", "Handouts are on the reading list page."], ["h2", "Schedule"], ["div", "Week 1: The Moon"], ["div", "Week 2: The planets"],
    ["div", "Week 3: Star clusters"], ["div", "Week 4: Guest lecture"], ["div", "Week 5: Roof observation"]]},
  lift: {lang: "zh", title: "物业通知", lines: [
    ["h2", "电梯检修"], ["p", "检修时间定在下周一上午九点到十二点。"], ["p", "检修期间请走楼梯，门禁照常使用。"], ["p", "如有疑问请联系值班室。"]]},
  hall: {lang: "en", title: "Community Hall Hire", lines: [
    ["h2", "Booking a room"], ["p", 'Fill in the <a href="https://example.org/hall-2026">booking form</a> by Friday to reserve a slot.'],
    ["p", "Parking is free after 6 p.m."]]},
};
const LABELS = {
  en: {bold: "Bold", italic: "Italic", underline: "Underline", strikeThrough: "Strikethrough", hiliteColor: "Highlight", link: "Link", address: "Web address", apply: "Apply"},
  zh: {bold: "加粗", italic: "斜体", underline: "下划线", strikeThrough: "删除线", hiliteColor: "高亮", link: "链接", address: "网址", apply: "确定"},
};
const DOCUMENT = DOCUMENTS[new URLSearchParams(location.search).get("doc")];
const LABEL = LABELS[DOCUMENT.lang];
document.documentElement.lang = DOCUMENT.lang === "zh" ? "zh-CN" : "en";
document.title = DOCUMENT.title;
find("title").textContent = DOCUMENT.title;
const paper = find("paper");
let saved = null, added = 0;

function addLine(tag, html, after = null) {
  const line = make(tag, {id: `b${++added}`, contentEditable: "true", spellcheck: false, innerHTML: html});
  line.onkeydown = event => {
    if (event.key !== "Enter") return;
    event.preventDefault();
    addLine(tag === "h2" ? "p" : tag, "", line).focus();
  };
  if (after) after.after(line);
  else paper.append(line);
  return line;
}
DOCUMENT.lines.forEach(([tag, html]) => addLine(tag, html));

const MARKS = {
  bold: element => ["B", "STRONG"].includes(element.tagName),
  italic: element => ["I", "EM"].includes(element.tagName),
  underline: element => element.tagName === "U",
  strike: element => ["S", "STRIKE"].includes(element.tagName),
  highlight: element => !!element.style.backgroundColor && element.style.backgroundColor !== "transparent",
  link: element => element.tagName === "A",
};
// The stretches of a line under one kind of mark, joined where they touch.
function marked(line, isMarked) {
  const walker = document.createTreeWalker(line, NodeFilter.SHOW_TEXT), pieces = [];
  let open = false;
  while (walker.nextNode()) {
    let element = walker.currentNode.parentElement;
    while (element !== line && !isMarked(element)) element = element.parentElement;
    const inside = element !== line;
    if (inside) pieces.push((open ? pieces.pop() : "") + walker.currentNode.data);
    open = inside;
  }
  return pieces;
}
const read = () => [...paper.children].map(line => ({
  tag: line.tagName.toLowerCase(), text: line.textContent.replace(/\u00a0/g, " "),
  ...Object.fromEntries(Object.entries(MARKS).map(([name, isMarked]) => [name, marked(line, isMarked)])),
  addresses: [...line.querySelectorAll("a")].map(anchor => anchor.getAttribute("href")),
}));
// Adding a line shifts the ones below, so the check gets both whole documents instead of a difference.
const start = read();
window.appState = () => ({start, lines: read()});

const anchorOf = node => (node.nodeType === Node.TEXT_NODE ? node.parentElement : node).closest("#paper a");
for (const command of ["bold", "italic", "underline", "strikeThrough", "hiliteColor", "link"]) {
  const button = make("button", {id: command, textContent: LABEL[command]});
  // The selection in the text must survive the press.
  button.onmousedown = event => event.preventDefault();
  button.onclick = () => {
    if (command !== "link") {
      document.execCommand(command, false, command === "hiliteColor" ? "#ffe066" : null);
      return;
    }
    if (!getSelection().rangeCount || !paper.contains(getSelection().anchorNode)) return;
    saved = getSelection().getRangeAt(0).cloneRange();
    const anchor = anchorOf(saved.startContainer);
    if (saved.collapsed && !anchor) return;
    find("address").value = anchor?.getAttribute("href") ?? "";
    find("panel").hidden = false;
  };
  find("tools").append(button);
}
find("address-label").textContent = LABEL.address;
find("apply").textContent = LABEL.apply;
find("apply").onclick = () => {
  const address = find("address").value.trim();
  find("panel").hidden = true;
  if (!address) return;
  // Inside one link the address of that link changes, as in a word processor.
  const anchor = anchorOf(saved.startContainer);
  if (anchor && anchor === anchorOf(saved.endContainer)) {
    anchor.setAttribute("href", address);
    return;
  }
  getSelection().removeAllRanges();
  getSelection().addRange(saved);
  document.execCommand("createLink", false, address);
};
