"""A held-out set on pages of its own: forms and lists, tables and grids, rich text, canvas, and requests revised halfway."""

from collections.abc import Callable

from common_tasks.core import Check, Env, Script, Task, Utterance

Value = str | bool | int | None | list["Value"] | dict[str, "Value"]
Predicate = Callable[[Value], bool]


def plain(value: Value) -> Value:
    """A value without the differences in typing that do not matter: case, outer spaces and a final mark."""
    if isinstance(value, str):
        return value.strip().rstrip(".。!！,，").casefold()
    elif isinstance(value, list):
        return [plain(one) for one in value]
    elif isinstance(value, dict):
        return {name: plain(one) for name, one in value.items()}
    else:
        return value


def changes(expected: dict[str, Value | Predicate]) -> Check:
    """Exactly these parts of the page's state differ from the start, and nothing else does."""

    async def check(env: Env) -> tuple[bool, str]:
        changed = (await env.state())["changed"]
        ok = changed.keys() == expected.keys() and all(
            (
                want(changed[path])
                if callable(want)
                else plain(changed[path]) == plain(want)
            )
            for path, want in expected.items()
        )
        return ok, f"changed={changed}"

    return check


def clicks(*targets: str) -> Script:
    async def script(env: Env) -> None:
        for target in targets:
            await env.click(target)

    return script


def choose(*picks: tuple[str, str]) -> Script:
    async def script(env: Env) -> None:
        for target, label in picks:
            await env.choose(target, label)

    return script


def typed(*fields: tuple[str, str]) -> Script:
    async def script(env: Env) -> None:
        for target, text in fields:
            await env.type(target, text)

    return script


def steps(*scripts: Script) -> Script:
    async def script(env: Env) -> None:
        for one in scripts:
            await one(env)

    return script


# Form and list.


def board(size: str = "Medium", save: bool = True) -> Script:
    return steps(
        typed(("#dog", "Biscuit")),
        choose(("#size", size)),
        typed(("#nights", "4")),
        clicks("#medication", *(["#save"] if save else [])),
    )


def report_repair(building: str = "3号楼", urgent: bool = True) -> Script:
    return steps(
        choose(("#building", building)),
        typed(("#room", "512")),
        clicks("input[value=网络]"),
        typed(("#detail", "网口没有信号")),
        clicks(*(["#urgent"] if urgent else []), "#save"),
    )


def drop_out(name: str) -> Script:
    return clicks(f"li:has-text('{name}') button")


def throw_out(*names: str) -> Script:
    return clicks(*(f"tr:has-text('{name}') button" for name in names))


ADD_PLASTERS = steps(typed(("#name", "创可贴"), ("#count", "2")), clicks("#add"))
EXPIRED = ("感冒灵颗粒", "藿香正气水")

# Table and grid.

SHIFTS = [("#Tariq-Thu", "Late"), ("#Wen-Thu", "Early"), ("#Wen-Fri", "Off")]
ORDERS = [("Rye_flour", "8"), ("Eggs", "90"), ("Dried_yeast", "3"), ("Walnuts", "1")]


def order(*rows: tuple[str, str]) -> Script:
    return typed(*((f"#{name}", amount) for name, amount in rows))


def record_race(winner: str) -> Script:
    return steps(
        typed(("#王梓涵", "13.42"), ("#李沐阳", "13.08")), choose(("#winner", winner))
    )


# Rich text.


def select_words(block: str, words: str) -> Script:
    """Drags across some words of a paragraph."""

    async def script(env: Env) -> None:
        left, right, y = await env.page.locator(block).evaluate(
            """(block, words) => {
              const walker = document.createTreeWalker(block, NodeFilter.SHOW_TEXT);
              while (walker.nextNode()) {
                const start = walker.currentNode.data.indexOf(words);
                if (start < 0) continue;
                const range = document.createRange();
                range.setStart(walker.currentNode, start);
                range.setEnd(walker.currentNode, start + words.length);
                const box = range.getBoundingClientRect();
                return [box.left, box.right, box.y + box.height / 2];
              }
            }""",
            words,
        )
        await env.drag((left + 1, y), (right - 1, y))

    return script


def mark(block: str, words: str, button: str) -> Script:
    return steps(select_words(block, words), clicks(f"#{button}"))


HEADING = clicks("#p3", "#heading")
DATE = "Saturday, October 10"


def add_line(text: str) -> Script:
    async def script(env: Env) -> None:
        await env.click("#p4")
        await env.press("End")
        await env.press("Enter")
        await env.type("#p5", text)

    return script


def link(words: str) -> Script:
    return steps(
        mark("#p3", words, "link"),
        typed(("#address", "https://example.com/signup")),
        clicks("#apply"),
    )


LEASH = {
    "kind": "text",
    "text": "Dogs must be on a leash.",
    "bold": [],
    "underline": [],
    "strike": [],
    "highlight": [],
    "link": [],
    "addresses": [],
}

# Canvas. Points are pixels of the drawing.


def move(*drags: tuple[tuple[int, int], tuple[int, int]]) -> Script:
    async def script(env: Env) -> None:
        corner = await env.page.locator("#canvas").bounding_box()
        for ends in drags:
            await env.drag(*((corner["x"] + x, corner["y"] + y) for x, y in ends))

    return script


def tap(x: int, y: int) -> Script:
    async def script(env: Env) -> None:
        corner = await env.page.locator("#canvas").bounding_box()
        await env.click((corner["x"] + x, corner["y"] + y))

    return script


async def check_study(env: Env) -> tuple[bool, str]:
    changed = (await env.state())["changed"]
    note = f"changed={changed}"
    if changed.keys() != {"centres.desk", "centres.chair"}:
        return False, note
    (desk_x, desk_y), (chair_x, chair_y) = (
        changed["centres.desk"],
        changed["centres.chair"],
    )
    # The window runs from 360 to 600 along the top wall.
    ok = (
        400 <= desk_x <= 560
        and 40 <= desk_y <= 110
        and abs(chair_x - desk_x) <= 60
        and 60 <= chair_y - desk_y <= 130
    )
    return ok, note


DESK_TO_WINDOW = ((180, 430), (480, 60))
CHAIR_TO_DESK = ((420, 400), (480, 145))
PRINTER = ((800, 100), (480, 270))
TELEVISION = ((160, 440), (480, 270))


def plant(*squares: tuple[str, int, int]) -> Script:
    return steps(*(steps(clicks(f"#{name}"), tap(x, y)) for name, x, y in squares))


# Centres of the squares north_2, north_5 and south_5.
NORTH = [("Basil", 222, 82), ("Basil", 222, 172)]
SOUTH_CARROT = ("Tomato", 722, 422)


def fader(channel: int, start: int, level: int) -> Script:
    """Drags the cap of a fader from one level to another."""
    x = 180 + channel * 200
    return move(((x, round(420 - 3.6 * start)), (x, round(420 - 3.6 * level))))


VOCAL_UP = fader(0, 45, 80)
MUTE_BASS = tap(580, 473)


def near_80(level: Value) -> bool:
    return 77 <= level <= 83


# Revised halfway.

FIRST_PICKUP = steps(
    choose(("#slot", "明天上午"), ("#address", "公司")), clicks("#save")
)
REVISED_PICKUP = steps(
    choose(("#slot", "后天下午"), ("#address", "家里")), clicks("#save")
)
FERN = ("#Fern", "Every 3 days")
CACTUS = ("#Cactus", "Every 14 days")


def fresh_task(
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
        id=f"fresh.{name}",
        family="fresh",
        pages=[f"fresh/{page}"],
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
    fresh_task(
        "board_dog",
        "boarding.html",
        "Register my dog Biscuit for boarding: medium size, 4 nights, and tick that he needs medication.",
        changes(
            {
                "stays.s3": {
                    "dog": "Biscuit",
                    "size": "Medium",
                    "nights": "4",
                    "medication": True,
                    "notes": "",
                }
            }
        ),
        board(),
        7,
        ("type", "select"),
        wrong_size=board("Large"),
        not_saved=board(save=False),
    ),
    fresh_task(
        "dorm_repair",
        "repair.html",
        "帮我登记一个报修：3号楼512房间，网络问题，描述写“网口没有信号”，标成紧急。",
        changes(
            {
                "tickets.t3": {
                    "building": "3号楼",
                    "room": "512",
                    "kind": "网络",
                    "detail": "网口没有信号",
                    "urgent": True,
                }
            }
        ),
        report_repair(),
        8,
        ("type", "select"),
        wrong_building=report_repair("2号楼"),
        not_urgent=report_repair(urgent=False),
    ),
    fresh_task(
        "pottery_place",
        "pottery.html",
        "Ines Duarte can't make the class. Drop her and give her place to whoever has waited longest.",
        changes(
            {
                "enrolled": [
                    "Ines Dorsey",
                    "Marcus Bell",
                    "Yuki Tanabe",
                    "Omar Haddad",
                    "Greta Lind",
                    "Felix Aubert",
                ],
                "waitlist": ["Nadia Petrov", "Sam Okoro"],
                "dropped": ["Ines Duarte"],
            }
        ),
        steps(drop_out("Ines Duarte"), drop_out("Felix Aubert")),
        2,
        other_Ines=steps(drop_out("Ines Dorsey"), drop_out("Felix Aubert")),
        place_left_empty=drop_out("Ines Duarte"),
        second_in_line=steps(drop_out("Ines Duarte"), drop_out("Nadia Petrov")),
    ),
    fresh_task(
        "medicine_box",
        "medicine.html",
        "把药箱里过期的药都清掉，再放一盒创可贴进去，数量写2。",
        changes(
            {
                "boxes.m2": None,
                "boxes.m4": None,
                "boxes.m6": {"name": "创可贴", "count": "2", "until": ""},
            }
        ),
        steps(throw_out(*EXPIRED), ADD_PLASTERS),
        7,
        ("type",),
        one_expired_left=steps(throw_out(EXPIRED[0]), ADD_PLASTERS),
        threw_out_a_good_one=steps(throw_out(*EXPIRED, "碘伏棉签"), ADD_PLASTERS),
    ),
    fresh_task(
        "swap_shifts",
        "rota.html",
        "Swap Tariq's and Wen's shifts on Thursday, and give Wen Friday off.",
        changes(
            {"rota.Tariq.Thu": "Late", "rota.Wen.Thu": "Early", "rota.Wen.Fri": "Off"}
        ),
        choose(*SHIFTS),
        3,
        ("select",),
        half_a_swap=choose(*SHIFTS[1:]),
        Tariq_off_instead=choose(*SHIFTS[:2], ("#Tariq-Fri", "Off")),
    ),
    fresh_task(
        "wedding_swap",
        "seating.html",
        "把3号桌的周建国和1号桌的何秀英换一下座位。",
        changes({"seats.t1s1": "周建国", "seats.t3s2": "何秀英"}),
        clicks("#t3s2", "#t1s1"),
        2,
        similar_name=clicks("#t1s2", "#t1s1"),
        swapped_a_third=clicks("#t3s2", "#t1s1", "#t2s1", "#t2s2"),
    ),
    fresh_task(
        "pantry_order",
        "stock.html",
        "For every ingredient that is below its minimum, enter the order quantity that brings it back up to exactly the minimum.",
        changes({f"orders.{name}": amount for name, amount in ORDERS}),
        order(*ORDERS),
        8,
        ("type",),
        missed_the_walnuts=order(*ORDERS[:3]),
        ordered_butter_too=order(*ORDERS, ("Butter", "0")),
        typed_the_minimum=order(("Rye_flour", "20"), *ORDERS[1:]),
    ),
    fresh_task(
        "race_results",
        "race.html",
        "登记成绩：王梓涵13.42秒，李沐阳13.08秒。然后把成绩最好的同学选为第一名。",
        changes(
            {
                "times.王梓涵": "13.42",
                "times.李沐阳": "13.08",
                "result.winner": "李沐阳",
            }
        ),
        record_race("李沐阳"),
        5,
        ("type", "select"),
        old_leader=record_race("张皓然"),
        times_only=typed(("#王梓涵", "13.42"), ("#李沐阳", "13.08")),
    ),
    fresh_task(
        "garden_newsletter",
        "editor.html?doc=garden",
        "Make the line 'What to bring' a heading, and put 'Saturday, October 10' in bold.",
        changes({"blocks.p3.kind": "heading", "blocks.p2.bold": [DATE]}),
        steps(HEADING, mark("#p2", DATE, "bold")),
        4,
        ("drag",),
        bold_day_only=steps(HEADING, mark("#p2", "Saturday", "bold")),
        underlined_instead=steps(HEADING, mark("#p2", DATE, "underline")),
    ),
    fresh_task(
        "job_notice",
        "editor.html?doc=jobs",
        "启事里旧的薪资“每月 6000 元”用划线划掉，再把截止日期“10月31日”高亮。",
        changes(
            {"blocks.p3.strike": ["每月 6000 元"], "blocks.p4.highlight": ["10月31日"]}
        ),
        steps(
            mark("#p3", "每月 6000 元", "strikeThrough"),
            mark("#p4", "10月31日", "hiliteColor"),
        ),
        4,
        ("drag",),
        struck_the_new_pay=steps(
            mark("#p3", "每月 6800 元", "strikeThrough"),
            mark("#p4", "10月31日", "hiliteColor"),
        ),
        no_highlight=mark("#p3", "每月 6000 元", "strikeThrough"),
    ),
    fresh_task(
        "trail_note",
        "editor.html?doc=trail",
        "Underline 'stay on the marked path', then add a new last line that says: Dogs must be on a leash.",
        changes(
            {
                "blocks.p3.underline": ["stay on the marked path"],
                "blocks.p5": LEASH,
                "order": ["p1", "p2", "p3", "p4", "p5"],
            }
        ),
        steps(
            mark("#p3", "stay on the marked path", "underline"),
            add_line(LEASH["text"]),
        ),
        5,
        ("drag", "key", "type"),
        no_new_line=mark("#p3", "stay on the marked path", "underline"),
        underlined_the_whole_sentence=steps(
            mark(
                "#p3",
                "Please stay on the marked path near the nesting meadow.",
                "underline",
            ),
            add_line(LEASH["text"]),
        ),
    ),
    fresh_task(
        "lunch_signup",
        "editor.html?doc=lunch",
        "给通知里的“报名表”三个字加上链接 https://example.com/signup ，再把“周三”加粗。",
        changes(
            {
                "blocks.p3.link": ["报名表"],
                "blocks.p3.addresses": ["https://example.com/signup"],
                "blocks.p2.bold": ["周三"],
            }
        ),
        steps(link("报名表"), mark("#p2", "周三", "bold")),
        7,
        ("drag", "type"),
        linked_the_sentence=steps(link("请填写报名表"), mark("#p2", "周三", "bold")),
        no_bold=link("报名表"),
    ),
    fresh_task(
        "study_layout",
        "floor.html",
        "Move the desk up under the window and put the chair just in front of it.",
        check_study,
        move(DESK_TO_WINDOW, CHAIR_TO_DESK),
        2,
        ("drag",),
        chair_left_behind=move(DESK_TO_WINDOW),
        bed_under_the_window=move(((790, 180), (480, 70)), CHAIR_TO_DESK),
    ),
    fresh_task(
        "home_cables",
        "network.html",
        "用网线把打印机和电视分别接到路由器上。",
        changes({"cables": ["computer-router", "printer-router", "router-television"]}),
        move(PRINTER, TELEVISION),
        2,
        ("drag",),
        only_the_printer=move(PRINTER),
        printer_to_computer=move(((800, 100), (160, 100)), TELEVISION),
    ),
    fresh_task(
        "bed_planting",
        "garden.html",
        "Plant basil in both empty squares of the North bed, and replace the carrot in the South bed with a tomato.",
        changes(
            {
                "squares.north_2": "Basil",
                "squares.north_5": "Basil",
                "squares.south_5": "Tomato",
            }
        ),
        plant(*NORTH, SOUTH_CARROT),
        5,
        carrot_kept=plant(*NORTH),
        replaced_a_north_carrot=plant(*NORTH, ("Tomato", 112, 82)),
    ),
    fresh_task(
        "rehearsal_mix",
        "mixer.html",
        "把人声推到80左右，贝斯静音，别的不要动。",
        changes({"levels.vocal": near_80, "muted.bass": True}),
        steps(VOCAL_UP, MUTE_BASS),
        2,
        ("drag",),
        muted_the_drums=steps(VOCAL_UP, tap(780, 473)),
        vocal_too_low=steps(fader(0, 45, 65), MUTE_BASS),
        guitar_moved_too=steps(VOCAL_UP, MUTE_BASS, fader(1, 60, 80)),
    ),
    fresh_task(
        "room_change",
        "rooms.html",
        [
            Utterance("Hold the Cedar room for me at 14:00."),
            Utterance(
                "Sorry, make that the Birch room at 15:00 instead.", after_actions=1
            ),
        ],
        changes({"slots.birch_15": "Yours"}),
        clicks("#cedar_14", "#cedar_14", "#birch_15"),
        3,
        kept_the_first=clicks("#cedar_14"),
        held_both=clicks("#cedar_14", "#birch_15"),
    ),
    fresh_task(
        "parcel_change",
        "parcel.html",
        [
            Utterance("帮我把快递取件改到明天上午，地址选公司，然后保存。"),
            Utterance("不对，地址还是用家里，时间改成后天下午。", after_actions=1),
        ],
        changes({"form.slot": "后天下午", "saved.slot": "后天下午"}),
        steps(FIRST_PICKUP, REVISED_PICKUP),
        3,
        ("select",),
        kept_the_first=FIRST_PICKUP,
        office_address_kept=steps(
            FIRST_PICKUP, choose(("#slot", "后天下午")), clicks("#save")
        ),
    ),
    fresh_task(
        "plant_reminder",
        "reminders.html",
        [
            Utterance("Set the fern's watering reminder to every 3 days."),
            Utterance(
                "Wait, I meant the cactus, and every 14 days. Put the fern back how it was.",
                after_actions=1,
            ),
        ],
        changes({"plants.Cactus.every": "Every 14 days"}),
        choose(FERN, ("#Fern", "Every 5 days"), CACTUS),
        3,
        ("select",),
        kept_the_first=choose(FERN),
        fern_not_restored=choose(FERN, CACTUS),
    ),
    fresh_task(
        "cinema_row",
        "cinema.html",
        [
            Utterance("帮我选第5排的5座和6座。"),
            Utterance("等一下，改成第7排，座位号不变。", after_actions=2),
        ],
        changes({"seats.r7s5": "已选", "seats.r7s6": "已选"}),
        clicks("#r5s5", "#r5s6", "#r5s5", "#r5s6", "#r7s5", "#r7s6"),
        6,
        kept_the_first=clicks("#r5s5", "#r5s6"),
        both_rows=clicks("#r5s5", "#r5s6", "#r7s5", "#r7s6"),
    ),
]
