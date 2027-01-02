const DOCUMENTS = {
  garden: {lang: "en", title: "Allotment Newsletter", blocks: [
    "Autumn work day at the Elm Street allotments", "Join us on Saturday, October 10, from nine until noon.",
    "What to bring", "Gloves, a trowel and something warm to drink."]},
  trail: {lang: "en", title: "Trail Notes", blocks: [
    "Fernhollow loop", "The loop is five kilometres and takes about two hours.",
    "Please stay on the marked path near the nesting meadow.", "The car park closes at dusk."]},
  jobs: {lang: "zh", title: "招聘启事", blocks: [
    "青禾书店招募周末店员", "工作内容：整理书架、收银、协助读书会。", "薪资：每月 6000 元，现调整为每月 6800 元。", "请在10月31日之前投递简历。"]},
  lunch: {lang: "zh", title: "部门聚餐通知", blocks: [
    "秋季部门聚餐", "时间定在周三晚上六点半，地点是河畔小馆。", "参加的同事请填写报名表。", "忌口请提前告诉阿珍。"]},
};
const LABELS = {
  en: {bold: "Bold", underline: "Underline", strikeThrough: "Strikethrough", hiliteColor: "Highlight", heading: "Heading", link: "Link", address: "Web address", apply: "Apply"},
  zh: {bold: "加粗", underline: "下划线", strikeThrough: "划线", hiliteColor: "高亮", heading: "小标题", link: "链接", address: "网址", apply: "确定"},
};
const DOCUMENT = DOCUMENTS[new URLSearchParams(location.search).get("doc")];
const LABEL = LABELS[DOCUMENT.lang];
document.documentElement.lang = DOCUMENT.lang === "zh" ? "zh-CN" : "en";
document.title = DOCUMENT.title;
find("title").textContent = DOCUMENT.title;
const paper = find("paper");
let current = null, saved = null, added = 0;

function addBlock(text, after = null) {
  const block = make("div", {id: `p${++added}`, className: "block", contentEditable: "true", spellcheck: false, textContent: text});
  block.dataset.kind = "text";
  block.onfocus = () => { current = block; };
  block.onkeydown = event => {
    if (event.key !== "Enter") return;
    event.preventDefault();
    addBlock("", block).focus();
  };
  if (after) after.after(block);
  else paper.append(block);
  return block;
}
DOCUMENT.blocks.forEach(text => addBlock(text));

const MARKS = {
  bold: element => ["B", "STRONG"].includes(element.tagName),
  underline: element => element.tagName === "U",
  strike: element => ["S", "STRIKE"].includes(element.tagName),
  highlight: element => !!element.style.backgroundColor && element.style.backgroundColor !== "transparent",
  link: element => element.tagName === "A",
};
// The stretches of a block under one kind of mark, joined where they touch.
function marked(block, isMarked) {
  const walker = document.createTreeWalker(block, NodeFilter.SHOW_TEXT), pieces = [];
  let open = false;
  while (walker.nextNode()) {
    let element = walker.currentNode.parentElement;
    while (element !== block && !isMarked(element)) element = element.parentElement;
    const inside = element !== block;
    if (inside) pieces.push((open ? pieces.pop() : "") + walker.currentNode.data);
    open = inside;
  }
  return pieces;
}
const read = () => ({
  order: [...paper.children].map(block => block.id),
  blocks: Object.fromEntries([...paper.children].map(block => [block.id, {
    kind: block.dataset.kind, text: block.textContent.replace(/\u00a0/g, " "),
    ...Object.fromEntries(Object.entries(MARKS).map(([name, isMarked]) => [name, marked(block, isMarked)])),
    addresses: [...block.querySelectorAll("a")].map(anchor => anchor.getAttribute("href")),
  }])),
});
track({}, read);

for (const command of ["bold", "underline", "strikeThrough", "hiliteColor", "heading", "link"]) {
  const button = make("button", {id: command, textContent: LABEL[command]});
  // The selection in the text must survive the press.
  button.onmousedown = event => event.preventDefault();
  button.onclick = () => {
    if (command === "heading") {
      if (current) current.dataset.kind = current.dataset.kind === "heading" ? "text" : "heading";
    } else if (command === "link") {
      if (getSelection().isCollapsed) return;
      saved = getSelection().getRangeAt(0).cloneRange();
      find("panel").hidden = false;
    } else {
      document.execCommand(command, false, command === "hiliteColor" ? "#ffe066" : null);
    }
  };
  find("tools").append(button);
}
find("address-label").textContent = LABEL.address;
find("apply").textContent = LABEL.apply;
find("apply").onclick = () => {
  const address = find("address").value.trim();
  find("panel").hidden = true;
  find("address").value = "";
  if (!address) return;
  getSelection().removeAllRanges();
  getSelection().addRange(saved);
  document.execCommand("createLink", false, address);
};
