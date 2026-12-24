"""Prints what a process on this Mac may do: read the screen, read other apps, move the mouse, click and type."""
import os, subprocess, time
import AppKit, ApplicationServices as AX, Quartz as Q

os.makedirs("shots", exist_ok=True)


def attr(element, name):
    return AX.AXUIElementCopyAttributeValue(element, name, None)[1]


def walk(element, depth=0):
    yield element
    if depth < 14:
        for child in attr(element, "AXChildren") or []:
            yield from walk(child, depth + 1)


def app(bundle):
    for _ in range(40):
        found = AppKit.NSRunningApplication.runningApplicationsWithBundleIdentifier_(bundle)
        if found and attr(AX.AXUIElementCreateApplication(found[0].processIdentifier()), "AXWindows"):
            break
        time.sleep(0.5)
    return AX.AXUIElementCreateApplication(found[0].processIdentifier()) if found else None


def center(element):
    p = AX.AXValueGetValue(attr(element, "AXPosition"), AX.kAXValueCGPointType, None)[1]
    s = AX.AXValueGetValue(attr(element, "AXSize"), AX.kAXValueCGSizeType, None)[1]
    return p.x + s.width / 2, p.y + s.height / 2


def click(x, y):
    for kind in (Q.kCGEventMouseMoved, Q.kCGEventLeftMouseDown, Q.kCGEventLeftMouseUp):
        Q.CGEventPost(Q.kCGHIDEventTap, Q.CGEventCreateMouseEvent(None, kind, (x, y), 0))
        time.sleep(0.1)


def key(code, flags=0, text=None):
    for down in (True, False):
        event = Q.CGEventCreateKeyboardEvent(None, code, down)
        Q.CGEventSetFlags(event, flags)
        if text:
            Q.CGEventKeyboardSetUnicodeString(event, len(text), text)
        Q.CGEventPost(Q.kCGHIDEventTap, event)
        time.sleep(0.05)


def shot(name):
    start = time.time()
    code = subprocess.run(["screencapture", "-x", f"shots/{name}.png"]).returncode
    print(f"screencapture {name}: exit {code}, {time.time() - start:.2f} s", flush=True)


def check(name, run):
    try:
        print(name, "->", run(), flush=True)
    except Exception as error:
        print(name, "-> FAILED", repr(error)[:300], flush=True)


def colours():
    image = Q.CGWindowListCreateImage(Q.CGRectInfinite, Q.kCGWindowListOptionOnScreenOnly, 0, 0)
    data = bytes(Q.CGDataProviderCopyData(Q.CGImageGetDataProvider(image)))
    return f"{Q.CGImageGetWidth(image)}x{Q.CGImageGetHeight(image)}, {len({data[i:i + 4] for i in range(0, len(data) - 4, 4004)})} colours"


def move():
    Q.CGEventPost(Q.kCGHIDEventTap, Q.CGEventCreateMouseEvent(None, Q.kCGEventMouseMoved, (321, 234), 0))
    time.sleep(0.3)
    at = Q.CGEventGetLocation(Q.CGEventCreate(None))
    return f"pointer at {at.x:.0f},{at.y:.0f}, wanted 321,234"


def calculator():
    subprocess.run(["open", "-a", "Calculator"], check=True)
    calc = app("com.apple.calculator")
    time.sleep(3)
    found = list(walk(calc))
    names = lambda e: {str(attr(e, a)) for a in ("AXTitle", "AXDescription", "AXIdentifier")}
    for want in ({"7", "Seven"}, {"8", "Eight"}):
        click(*center(next(e for e in found if attr(e, "AXRole") == "AXButton" and names(e) & want)))
        time.sleep(0.5)
    shot("calculator")
    return [str(attr(e, "AXValue")) for e in walk(calc) if attr(e, "AXRole") == "AXStaticText"], "wanted 78"


def text_edit():
    path = os.path.abspath("note.txt")
    open(path, "w").close()
    subprocess.run(["open", "-a", "TextEdit", path], check=True)
    edit = app("com.apple.TextEdit")
    time.sleep(2)
    click(*center(next(e for e in walk(edit) if attr(e, "AXRole") == "AXTextArea")))
    for letter in "milk":
        key(0, text=letter)
    key(1, Q.kCGEventFlagMaskCommand)
    time.sleep(1.5)
    shot("textedit")
    return repr(open(path).read()), "wanted 'milk'"


shot("start")
check("may read the screen", Q.CGPreflightScreenCaptureAccess)
check("may post events", Q.CGPreflightPostEventAccess)
check("trusted for accessibility", AX.AXIsProcessTrusted)
check("screen image", colours)
check("move the mouse", move)
check("click Calculator 7 and 8", calculator)
check("type and save in TextEdit", text_edit)
check("front app", lambda: AppKit.NSWorkspace.sharedWorkspace().frontmostApplication().bundleIdentifier())
