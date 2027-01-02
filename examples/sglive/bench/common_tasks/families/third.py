"""A second held-out set on pages of its own: five tasks in a rich-text editor and five without rich text."""

from collections.abc import Callable
from copy import deepcopy

from common_tasks.core import Check, Env, Script, Task, Utterance
from common_tasks.families.fresh import (
    changes,
    choose,
    clicks,
    mark,
    move,
    plain,
    select_words,
    steps,
    typed,
)

Lines = list[dict]


def rewritten(edit: Callable[[Lines], None]) -> Check:
    """The document is the one at the start with exactly this edit."""

    async def check(env: Env) -> tuple[bool, str]:
        state = await env.state()
        want = deepcopy(state["start"])
        edit(want)
        return plain(state["lines"]) == plain(want), f"lines={state['lines']}"

    return check


# Rich text.


def write_over(line: str, words: str, text: str) -> Script:
    """Selects some words and types in their place, as the gateway does over a partial selection."""

    async def script(env: Env) -> None:
        await select_words(line, words)(env)
        await env.begin({"action": "type", "text": text})
        await env.page.keyboard.type(text)

    return script


def new_line(after: str, new: str, text: str) -> Script:
    async def script(env: Env) -> None:
        await env.click(after)
        await env.press("Enter")
        await env.type(new, text)

    return script


def set_address(address: str) -> Script:
    return steps(typed(("#address", address)), clicks("#apply"))


def link(line: str, words: str, address: str) -> Script:
    return steps(mark(line, words, "link"), set_address(address))


def edit_handbook(lines: Lines) -> None:
    lines[4]["text"] = "Shifts start on Thursday at 9 a.m."
    lines[5]["italic"] = ["closed-toe shoes"]


NEW_DAY = write_over("#b5", "Tuesday", "Thursday")
SHOES = mark("#b6", "closed-toe shoes", "italic")
MUSEUM = "下午三点参观陶瓷博物馆。"


def edit_kyoto(lines: Lines) -> None:
    lines[2]["underline"] = ["寄存行李"]
    added = {name: [] for name in lines[6]} | {"tag": "div", "text": MUSEUM}
    lines.insert(7, added)


ADD_MUSEUM = new_line("#b7", "#b10", MUSEUM)
LUGGAGE = mark("#b3", "寄存行李", "underline")
READING = "https://example.org/reading"


def edit_course(lines: Lines) -> None:
    lines[0]["link"] = ["reading list"]
    lines[0]["addresses"] = [READING]
    lines[5]["strike"] = ["Week 4: Guest lecture"]


LINK_READING = link("#b1", "reading list", READING)
CANCEL = mark("#b6", "Week 4: Guest lecture", "strikeThrough")


def edit_lift(lines: Lines) -> None:
    lines[1]["text"] = "检修时间定在下周三上午九点到十二点。"
    lines[2]["highlight"] = ["请走楼梯"]


NEW_DATE = write_over("#b2", "下周一", "下周三")
STAIRS = mark("#b3", "请走楼梯", "hiliteColor")
NEW_FORM = "https://example.org/hall-2027"


def edit_hall(lines: Lines) -> None:
    lines[1]["addresses"] = [NEW_FORM]
    lines[1]["bold"] = ["by Friday"]


FIX_LINK = steps(clicks("#b2 a", "#link"), set_address(NEW_FORM))
FRIDAY = mark("#b2", "by Friday", "bold")

# Form, table, list, canvas and a request revised halfway.


def borrow(due: str = "周五", cable: bool = True, send: bool = True) -> Script:
    return steps(
        typed(("#name", "林晓雯")),
        choose(("#device", "投影仪"), ("#due", due)),
        clicks(*(["#cable"] if cable else [])),
        typed(("#purpose", "社团招新宣讲")),
        clicks(*(["#submit"] if send else [])),
    )


def renew(*loans: str) -> Script:
    return clicks(*(f"#{loan}" for loan in loans))


RENEWALS = ("l1", "l3", "l6")


def tick(item: str) -> Script:
    return clicks(f"input[aria-label='完成{item}']")


def remove(item: str) -> Script:
    return clicks(f"li:has-text('{item}') button")


ADD_WATERING = steps(typed(("#item", "给阳台的花浇水")), clicks("#add"))

# Centres of cells of the planner, in pixels of the drawing.


def cell(day: int, hour: int) -> tuple[int, int]:
    return 160 + day * 160, 70 + (hour - 9) * 60


LAB = (cell(0, 10), cell(2, 14))
CHOIR = (cell(2, 11), cell(4, 16))

KEPT_YOGA = clicks("#tue_yoga")


def third_task(
    name: str,
    page: str,
    words: str | list[Utterance],
    check: Check,
    oracle: Script,
    min_actions: int,
    tags: tuple[str, ...] = (),
    **near_misses: Script,
) -> Task:
    return Task(
        id=f"third.{name}",
        family="third",
        pages=[f"third/{page}"],
        utterances=[Utterance(words)] if isinstance(words, str) else words,
        check=check,
        oracle=oracle,
        near_misses={
            key.replace("_", " "): script for key, script in near_misses.items()
        },
        min_actions=min_actions,
        tags=tags,
    )


TASKS = [
    third_task(
        "volunteer_handbook",
        "compose.html?doc=handbook",
        "In the handbook, shifts now start on Thursday, not Tuesday. Fix that, and put 'closed-toe shoes' in italics.",
        rewritten(edit_handbook),
        steps(NEW_DAY, SHOES),
        4,
        ("drag", "type"),
        day_not_changed=SHOES,
        whole_line_italic=steps(
            NEW_DAY,
            mark("#b6", "Wear closed-toe shoes and bring a water bottle.", "italic"),
        ),
        bold_instead=steps(NEW_DAY, mark("#b6", "closed-toe shoes", "bold")),
    ),
    third_task(
        "kyoto_plan",
        "compose.html?doc=kyoto",
        "在第二天安排的最后加一条“下午三点参观陶瓷博物馆。”，再给第一天里的“寄存行李”加下划线。",
        rewritten(edit_kyoto),
        steps(ADD_MUSEUM, LUGGAGE),
        5,
        ("drag", "key", "type"),
        added_to_the_third_day=steps(new_line("#b9", "#b10", MUSEUM), LUGGAGE),
        added_before_lunch=steps(new_line("#b6", "#b10", MUSEUM), LUGGAGE),
        no_underline=ADD_MUSEUM,
    ),
    third_task(
        "course_page",
        "compose.html?doc=course",
        "Link the words 'reading list' to https://example.org/reading, and strike through the whole Week 4 entry because it's cancelled.",
        rewritten(edit_course),
        steps(LINK_READING, CANCEL),
        7,
        ("drag", "type"),
        wrong_week=steps(
            LINK_READING, mark("#b5", "Week 3: Star clusters", "strikeThrough")
        ),
        linked_the_sentence=steps(
            link("#b1", "Handouts are on the reading list page.", READING), CANCEL
        ),
        not_struck=LINK_READING,
    ),
    third_task(
        "lift_notice",
        "compose.html?doc=lift",
        "电梯检修改到下周三了，把通知里的日期改过来，另外给“请走楼梯”这几个字加高亮。",
        rewritten(edit_lift),
        steps(NEW_DATE, STAIRS),
        4,
        ("drag", "type"),
        wrong_day=steps(write_over("#b2", "下周一", "下周二"), STAIRS),
        date_not_changed=STAIRS,
        highlighted_the_sentence=steps(
            NEW_DATE, mark("#b3", "检修期间请走楼梯，门禁照常使用。", "hiliteColor")
        ),
    ),
    third_task(
        "hall_link",
        "compose.html?doc=hall",
        "The 'booking form' link goes to last year's page. Point it to https://example.org/hall-2027 and make 'by Friday' bold.",
        rewritten(edit_hall),
        steps(FIX_LINK, FRIDAY),
        7,
        ("drag", "type"),
        old_address_kept=FRIDAY,
        linked_other_words=steps(link("#b2", "by Friday", NEW_FORM), FRIDAY),
        no_bold=FIX_LINK,
    ),
    third_task(
        "projector_loan",
        "loan.html",
        "帮我提交一个器材借用申请：借用人林晓雯，借投影仪，周五归还，需要HDMI线，用途写“社团招新宣讲”。",
        changes(
            {
                "requests.r3": {
                    "name": "林晓雯",
                    "device": "投影仪",
                    "due": "周五",
                    "cable": True,
                    "purpose": "社团招新宣讲",
                }
            }
        ),
        borrow(),
        8,
        ("type", "select"),
        wrong_day=borrow("周四"),
        no_cable=borrow(cable=False),
        not_submitted=borrow(send=False),
    ),
    third_task(
        "loan_renewals",
        "library.html",
        "Renew every loan of Priya Nair's that is due before 15 June, except books that someone else has reserved.",
        changes({f"renewed.{loan}": True for loan in RENEWALS}),
        renew(*RENEWALS),
        3,
        renewed_a_reserved_book=renew(*RENEWALS, "l4"),
        renewed_a_later_one=renew(*RENEWALS, "l7"),
        renewed_the_other_Priya=renew(*RENEWALS, "l2"),
        stopped_early=renew(*RENEWALS[:2]),
    ),
    third_task(
        "week_errands",
        "todo.html",
        "待办里“取干洗的衣服”办完了，打个勾；“退图书馆的书”不用做了，移除；再加一项“给阳台的花浇水”。",
        changes(
            {
                "items": [
                    {"text": "取快递", "done": False},
                    {"text": "取干洗的衣服", "done": True},
                    {"text": "还邻居的梯子", "done": False},
                    {"text": "交电费", "done": False},
                    {"text": "预约体检", "done": False},
                    {"text": "给阳台的花浇水", "done": False},
                ]
            }
        ),
        steps(tick("取干洗的衣服"), remove("退图书馆的书"), ADD_WATERING),
        5,
        ("type",),
        ticked_the_parcel=steps(tick("取快递"), remove("退图书馆的书"), ADD_WATERING),
        removed_the_ladder=steps(
            tick("取干洗的衣服"), remove("还邻居的梯子"), ADD_WATERING
        ),
        nothing_added=steps(tick("取干洗的衣服"), remove("退图书馆的书")),
    ),
    third_task(
        "planner_moves",
        "planner.html",
        "On my week planner, move the chemistry lab to Wednesday at 14:00 and choir practice to Friday at 16:00.",
        changes(
            {"blocks.Chemistry lab": "Wed 14:00", "blocks.Choir practice": "Fri 16:00"}
        ),
        move(LAB, CHOIR),
        2,
        ("drag",),
        lab_only=move(LAB),
        moved_the_lecture=move((cell(1, 14), cell(2, 14)), CHOIR),
        an_hour_late=move((cell(0, 10), cell(2, 15)), CHOIR),
    ),
    third_task(
        "class_change",
        "classes.html",
        [
            Utterance("帮我报名周二晚上的瑜伽课。"),
            Utterance(
                "等一下，周二我有事。改报周四的普拉提，刚才那节瑜伽不要了。",
                after_actions=1,
            ),
        ],
        changes({"classes.thu_pilates": "已报名"}),
        clicks("#tue_yoga", "#tue_yoga", "#thu_pilates"),
        3,
        kept_the_first=KEPT_YOGA,
        held_both=clicks("#tue_yoga", "#thu_pilates"),
        same_class_on_thursday=clicks("#thu_yoga"),
    ),
]
