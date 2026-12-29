#!/usr/bin/env python3
"""Fill cases.json with the box positions that Chrome computes.

Edit CASES below, then run this script from any folder. Each node is
(css, children); a leaf with content is an element of fixed size. Every box uses
border-box sizing and is positioned relative to its parent.
"""

import html
import json
import os
import re
import subprocess
import tempfile

CHROME = os.environ.get("CHROME", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome")
HERE = os.path.dirname(os.path.abspath(__file__))


def box(w, h, css=""):
    return (f"width:{w}px;height:{h}px;{css}", [])


def content(w, h, css=""):
    """A box whose content is w by h, like text that cannot wrap."""
    return (css + f";--content:{w} {h}", [])


def picture(w, h, css=""):
    """A picture with a natural size of w by h."""
    return (css + f";--natural:{w} {h}", [])


def words(n, w, h, css=""):
    """A text of n words, each w by h, that wraps between them."""
    return (css + f";--words:{n} {w} {h}", [])


CASES = []


def case(name, css, children, width=300, height=200):
    CASES.append({"name": name, "width": width, "height": height, "tree": (css, children)})


ALIGN = ["flex-start", "flex-end", "center", "space-between", "space-around", "space-evenly"]
three = [box(40, 20), box(50, 30), box(30, 10)]

for d in ["row", "column", "row-reverse", "column-reverse"]:
    for j in ALIGN:
        case(f"justify {d} {j}", f"display:flex;flex-direction:{d};justify-content:{j};width:200px;height:150px", three)
    for a in ["flex-start", "flex-end", "center", "stretch"]:
        case(f"items {d} {a}", f"display:flex;flex-direction:{d};align-items:{a};width:200px;height:150px",
             [box(40, 20), content(50, 30), content(30, 10, "margin:3px 4px 5px 6px")])
for c in ALIGN + ["stretch"]:
    for d in ["row", "column"]:
        case(f"content {d} {c}", f"display:flex;flex-direction:{d};flex-wrap:wrap;align-content:{c};width:120px;height:110px;gap:4px 6px",
             [box(50, 30), box(50, 20), content(40, 25), box(60, 15)])
for j in ALIGN:
    case(f"overflow {j}", f"display:flex;justify-content:{j};width:100px", [box(80, 20, "flex-shrink:0"), box(70, 20, "flex-shrink:0")])

for d in ["row", "row-reverse", "column", "column-reverse"]:
    for j in ALIGN:
        case(f"overflow {d} {j}", f"display:flex;flex-direction:{d};justify-content:{j};width:60px;height:30px", [box(80, 20, "flex-shrink:0"), box(70, 20, "flex-shrink:0")])
        case(f"absolute in overflowing {d} {j}", f"display:flex;flex-direction:{d};justify-content:{j};width:40px;height:10px;padding:2px 3px", [box(90, 40, "position:absolute"), box(10, 4, "position:absolute")])
case("grow", "display:flex;width:300px", [("flex:1 1 0;height:10px", []), ("flex:2 1 0;height:10px", []), box(30, 10)])
case("grow below one", "display:flex;width:300px", [("flex:0.2 1 0;height:10px", []), ("flex:0.3 1 0;height:10px", [])])
case("grow with max", "display:flex;width:300px", [("flex:1 1 0;max-width:40px;height:10px", []), ("flex:1 1 0;height:10px", []), ("flex:1 1 0;height:10px", [])])
case("grow with min", "display:flex;width:300px", [("flex:1 1 0;min-width:180px;height:10px", []), ("flex:1 1 0;height:10px", []), ("flex:1 1 0;height:10px", [])])
case("grow from auto", "display:flex;width:300px", [content(100, 10, "flex-grow:1"), content(20, 10, "flex-grow:1")])
case("shrink", "display:flex;width:100px", [box(80, 10), box(80, 10, "flex-shrink:3"), box(20, 10, "flex-shrink:0")])
case("shrink with min", "display:flex;width:100px", [box(80, 10, "min-width:70px"), box(80, 10)])
case("shrink padding", "display:flex;width:60px", [box(80, 10, "padding:0 20px"), box(80, 10)])
case("automatic minimum", "display:flex;width:100px", [content(80, 10), content(80, 10)])
case("automatic minimum and size", "display:flex;width:100px", [content(80, 10, "width:60px"), content(80, 10, "width:150px")])
case("no automatic minimum when clipped", "display:flex;width:100px", [content(80, 10, "overflow:hidden"), content(80, 10)])
case("automatic minimum of flex 1", "display:flex;width:100px", [content(80, 10, "flex:1 1 0"), ("flex:1 1 0", [])])
case("automatic minimum column", "display:flex;flex-direction:column;height:50px;width:80px", [content(20, 40), content(20, 40, "overflow:hidden"), content(20, 40, "flex:1 1 0")])
case("basis", "display:flex;width:300px", [box(10, 10, "flex-basis:70px"), box(10, 10, "flex-basis:25%"), box(10, 10, "flex-basis:auto")])
case("basis column", "display:flex;flex-direction:column;width:100px;height:200px", [box(10, 10, "flex-basis:70px"), box(10, 10, "flex-basis:25%")])
case("basis percent, no height", "display:flex;flex-direction:column;width:100px", [content(10, 10, "flex-basis:25%"), content(10, 12, "flex-basis:70px")])
case("wrap and grow", "display:flex;flex-wrap:wrap;width:120px;gap:5px", [box(50, 10, "flex-grow:1"), box(50, 12, "flex-grow:1"), box(50, 14, "flex-grow:1")])
case("wrap with one line", "display:flex;flex-wrap:wrap;width:200px;height:90px", [content(20, 10), content(20, 30)])
case("wrap in fit width", "", [("display:flex;position:absolute;flex-wrap:wrap", [box(70, 10), box(70, 10), box(70, 10)])], 170)
case("gap percent", "display:flex;width:200px;height:100px;column-gap:10%", three)
case("padding and border", "display:flex;width:200px;height:100px;padding:5px 6px 7px 8px;border:solid;border-width:1px 2px 3px 4px", [content(20, 10), box(20, 10, "margin:auto")])
case("padding percent", "display:flex;width:50%;padding:10%", [box(20, 10, "margin:10%")])
case("auto margins row", "display:flex;width:200px;height:80px", [box(20, 10, "margin-left:auto"), box(20, 10, "margin:auto"), box(20, 10, "margin-top:auto")])
case("auto margins column", "display:flex;flex-direction:column;width:200px;height:100px", [box(20, 10, "margin-top:auto"), box(20, 10, "margin-left:auto"), content(20, 10, "margin:auto")])
case("auto margins overflow", "display:flex;width:50px;height:5px", [box(80, 10, "margin:auto;flex-shrink:0")])
case("percent sizes", "display:flex;width:200px;height:100px", [("width:25%;height:50%", []), ("width:50%;height:100%", [])])
case("percent without parent size", "display:flex;align-items:flex-start", [("", [content(80, 20, "width:50%;height:50%")]), content(10, 10)])
case("percent height in auto height", "display:flex;width:200px", [content(20, 30, "height:50%"), content(20, 10, "height:200%")])
case("percent under stretched item", "display:flex;width:200px;height:80px", [("width:60px", [("height:50%", []), content(10, 5, "width:100%")])])
case("percent under flexed item", "display:flex;flex-direction:column;width:100px;height:90px", [("flex:1 1 0", [("height:50%;width:50%", [])]), box(10, 10)])
case("min and max", "display:flex;align-items:flex-start;width:300px", [box(80, 50, "max-width:40px;min-height:70px"), box(10, 50, "min-width:30px;max-height:20px"), box(50, 50, "min-width:60px;max-width:40px")])
case("min percent", "display:flex;width:200px;height:100px;align-items:flex-start", [("min-width:25%;min-height:30%", []), box(90, 90, "max-width:20%;max-height:50%")])
case("stretch with max", "display:flex;width:200px;height:100px", [content(20, 10, "max-height:60px"), content(20, 10, "min-height:130px")])
case("container min height", "display:flex;flex-direction:column;width:100px;min-height:120px", [content(10, 10, "flex-grow:1"), content(10, 20)])
case("container max height", "display:flex;flex-direction:column;width:100px;max-height:50px", [box(10, 40), box(10, 40)])
case("container min height row", "display:flex;width:100px;min-height:60px", [content(10, 10), box(10, 20, "align-self:flex-end")])
case("self", "display:flex;width:200px;height:80px;align-items:center", [box(20, 10), content(20, 10, "align-self:stretch"), box(20, 10, "align-self:flex-start"), box(20, 10, "align-self:flex-end")])
case("hidden", "display:flex;width:200px;gap:10px", [box(20, 10), box(20, 10, "display:none"), box(20, 10)])
case("relative inset", "display:flex;width:200px;height:50px", [box(20, 10, "left:5px;top:7px"), box(20, 10, "right:5px;bottom:7px"), box(20, 10, "left:10%;right:50px")])
case("empty flex", "display:flex;padding:3px", [])
case("lone item in column", "display:flex;flex-direction:column;width:100px", [content(150, 10)])
case("nested flex", "display:flex;width:300px;height:100px;gap:10px", [
    ("display:flex;flex-direction:column;width:80px;gap:5px", [content(20, 10), content(20, 10, "flex-grow:1")]),
    ("display:flex;flex:1 1 0;flex-direction:column", [("display:flex;flex-grow:1", [content(20, 10, "flex-grow:1"), content(20, 10)]), box(10, 10)]),
])
case("nested fit width", "display:flex;width:300px;align-items:flex-start", [("display:flex;padding:4px;gap:3px", [content(20, 10), ("", [content(35, 8), content(25, 9)])]), content(20, 10)])
case("nested flex 1 in fit width", "display:flex;width:300px;align-items:flex-start", [("display:flex", [content(20, 10, "flex:1 1 0"), content(60, 10, "flex:1 1 0")])])
case("nested basis in fit width", "display:flex;width:300px;align-items:flex-start", [("display:flex", [content(20, 10, "flex-basis:50px"), content(60, 10)])])
case("holy grail", "display:flex;flex-direction:column;width:300px;height:200px", [
    box(300, 20), ("display:flex;flex:1 1 0", [("width:50px", []), ("flex:1 1 0;padding:5px", [content(40, 10)]), ("width:60px", [])]), ("height:15px", []),
])

case("padding percent on row items", "display:flex;width:300px", [content(32, 21, "padding:5%;flex-grow:0.5"), content(60, 10, "padding:0 5%"), content(20, 10)])
case("padding percent on shrinking items", "display:flex;width:100px", [content(60, 10, "padding:0 10%"), content(60, 10, "padding:0 5%;overflow:hidden")])
case("padding percent in a column", "display:flex;flex-direction:column;align-items:flex-start;width:200px", [content(60, 10, "padding:5%"), content(20, 10, "padding:5% 10%")])
case("padding percent in fit width", "display:flex;width:200px;align-items:flex-start", [("display:flex", [content(60, 10, "padding:0 10%"), content(20, 10)])])
case("padding percent, absolute", "width:200px;height:100px", [content(60, 10, "position:absolute;left:0;top:0;padding:5%")])
for shrink in [0, 1]:
    for grow in [0, 1]:
        for w in [20, 80]:
            case(f"basis in fit width, grow {grow} shrink {shrink} content {w}", "display:flex;width:300px;align-items:flex-start",
                 [("display:flex", [content(w, 10, f"flex:{grow} {shrink} 50px"), content(30, 10)]), content(10, 10)])
            case(f"basis in narrow fit width, grow {grow} shrink {shrink} content {w}", "display:flex;width:60px;align-items:flex-start",
                 [("display:flex", [content(w, 10, f"flex:{grow} {shrink} 50px"), content(30, 10)]), content(10, 10)])
case("basis and width in fit width", "display:flex;width:300px;align-items:flex-start", [("display:flex", [box(10, 10, "flex:0 0 70px"), box(90, 10, "flex-basis:40px"), box(20, 10, "flex:0 0 60px;max-width:30px")])])
for limits in ["min-height:100px", "max-height:30px", "height:100px"]:
    case(f"percent height in block with {limits}", f"width:100px;{limits}", [("height:50%", [content(20, 8)]), content(10, 40)])
    case(f"percent height in row with {limits}", f"display:flex;width:100px;{limits}", [content(20, 8, "height:50%"), content(10, 40), ("", [content(10, 8, "height:50%")])])
    case(f"percent height in column with {limits}", f"display:flex;flex-direction:column;width:100px;{limits}", [content(20, 8, "height:50%;flex-shrink:0"), ("flex-grow:1", [content(10, 8, "height:50%")])])
    case(f"percent limits in column with {limits}", f"display:flex;flex-direction:column;width:100px;{limits}", [content(20, 8, "min-height:50%"), content(20, 30, "max-height:10%;top:10%")])
case("basis percent and height, no container height", "display:flex;flex-direction:column;width:100px", [content(13, 12, "height:60px;flex-basis:50%"), content(10, 5)])
for limits in ["", "min-height:200px", "max-height:30px"]:
    for flex in ["1 1 0px", "0 0 40px", "0 1 50%"]:
        case(f"percent height under basis {flex} in column {limits}", f"display:flex;flex-direction:column;width:100px;{limits}", [content(20, 8, f"flex:{flex}"), (f"flex:{flex}", [("height:100%", [content(10, 4)])]), box(10, 20)])
case("percent padding in a wrapping column", "display:flex;flex-direction:column;flex-wrap:wrap;width:200px;height:60px", [("", [content(60, 8, "width:60px;padding:10%")]), ("", [content(60, 8, "width:60px;padding:10%")])])
case("basis in a narrow wrapping row", "display:flex;width:50px;align-items:flex-start", [("display:flex;flex-wrap:wrap", [content(60, 8, "flex:1 1 30px"), content(90, 14, "flex:0 0 40px")])])
case("wrapping column", "display:flex;flex-direction:column;flex-wrap:wrap;width:200px;height:60px", [content(60, 40), content(30, 40), ("", [("width:50%;height:5px", []), content(40, 10)])])
case("percent height in auto column", "display:flex;flex-direction:column;width:100px", [content(20, 8), ("", [content(10, 8, "height:50%")]), ("height:40px", [content(10, 8, "height:50%")])])
case("percent height in auto row", "display:flex;width:100px", [content(20, 80), ("", [content(10, 8, "height:50%")])])

case("block", "width:200px", [content(20, 10), content(30, 20, "margin:0 5px 0 10px"), box(50, 10)])
case("block margins", "width:200px;padding:5px;border:2px solid", [box(50, 10, "margin-bottom:8px"), box(50, 10, "margin-left:auto"), box(50, 10, "margin:0 auto"), box(50, 10, "margin:0 auto 0 7px")])
case("block limits", "width:200px", [("max-width:60px;min-height:15px", []), content(20, 30, "max-height:12px"), ("min-width:250px;height:5px", [])])
case("block percent", "width:200px;height:100px", [("width:50%;height:25%", []), ("width:25%;height:10px;margin-left:10%", []), content(20, 10, "padding:5%")])
case("block percent in auto height", "width:200px", [content(20, 10, "height:50%"), content(20, 12)])
case("block in block", "width:200px;padding:4px", [("padding:3px", [("padding:2px", [content(20, 10)])]), ("", [])])
case("block in flex", "display:flex;width:200px", [("padding:3px", [content(20, 10), content(60, 10)]), ("flex:1 1 0", [content(20, 10), content(500, 10)])])
case("block in flex column", "display:flex;flex-direction:column;width:200px;align-items:flex-start", [("padding:3px", [content(20, 10), content(60, 10)]), ("width:50%", [content(20, 10)])])
case("flex in block", "width:200px", [("display:flex;padding:3px;gap:2px", [content(20, 10), content(20, 14, "flex-grow:1")]), ("display:flex;flex-direction:column", [content(20, 10)])])
case("block relative inset", "width:200px;height:80px", [box(20, 10, "left:5px;top:10%"), box(20, 10, "bottom:3px")])
case("block hidden", "width:200px", [box(20, 10), ("display:none", [box(20, 10)]), box(20, 10)])

A = "position:absolute;"
for parent, name in [("width:200px;height:100px;padding:10px;border:3px solid", "block"),
                     ("display:flex;width:200px;height:100px;padding:10px;border:3px solid", "flex"),
                     ("display:flex;justify-content:center;align-items:flex-end;width:200px;height:100px;padding:10px", "aligned flex"),
                     ("display:flex;flex-direction:column;justify-content:flex-end;align-items:center;width:200px;height:100px", "column")]:
    case(f"absolute in {name}", parent, [
        box(30, 10), box(20, 10, A), box(20, 10, A + "left:5px"), box(20, 10, A + "right:5px;bottom:6px"),
        (A + "left:5px;right:15px;top:4px;bottom:8px", []), content(20, 10, A + "top:50%;left:25%"),
        (A + "width:50%;height:50%;right:0;top:0", []), box(20, 10, A + "left:0;right:0;margin:0 auto"),
        box(20, 10, A + "inset:0;margin:auto"), box(500, 10, A + "left:5px;right:15px"),
        content(20, 10, A + "left:0;right:0;max-width:50px;top:0"), box(30, 10),
    ])
case("absolute fit", "width:200px;height:100px", [(A + "left:20px;padding:5px", [content(30, 10), content(50, 10)]), ("display:flex;gap:4px;" + A + "right:10px;top:5px", [content(30, 10), content(50, 10)])])
case("absolute in auto height", "width:200px", [content(20, 30), (A + "top:0;bottom:0;width:10px", []), (A + "height:50%;width:10px;left:0;top:0", [])])

START = "align-items:flex-start;"
for css in ["", "width:50%", "width:100%", "max-width:100%", "height:50%", "max-height:30px", "min-height:90px", "max-width:30px", "width:80px;padding:5px 9px;border:2px solid"]:
    case(f"picture in a block {css}", "height:120px", [picture(60, 30, css)])
    case(f"picture in a pane {css}", "display:flex;width:300px;" + START,
         [box(60, 20), ("flex:1 1 0px", [("", [picture(400, 200, css)])])])
    for d in ["row", "column"]:
        case(f"picture in a {d} {css}", f"display:flex;flex-direction:{d};width:200px;height:120px;" + START, [picture(60, 30, css), box(20, 40)])
        case(f"large picture in a {d} {css}", f"display:flex;flex-direction:{d};width:200px;height:120px;" + START, [picture(400, 200, css), box(20, 40)])
for d in ["row", "column"]:
    for css in ["min-width:0;min-height:0", "flex-grow:1", "flex-shrink:0", "flex:1 1 0px;min-width:0;min-height:0", "flex-basis:50px"]:
        case(f"pictures {d} {css}", f"display:flex;flex-direction:{d};width:300px;height:200px;" + START, [picture(200, 200, css), picture(200, 200, css)])
        case(f"small pictures {d} {css}", f"display:flex;flex-direction:{d};width:300px;height:200px;" + START, [picture(40, 20, css), picture(40, 20)])
    case(f"wrapped pictures {d}", f"display:flex;flex-direction:{d};flex-wrap:wrap;align-content:flex-start;width:150px;height:90px;gap:5px;" + START,
         [picture(60, 30), picture(60, 40), picture(60, 30), picture(30, 60)])
for css in ["", "height:40px", "width:40px;height:40px", "width:40px", "min-height:40px", "min-width:40px", "height:50%"]:
    case(f"picture beside wide content {css}", "display:flex;width:200px;height:120px;" + START, [picture(60, 30, css), content(400, 20)])
    case(f"picture beside wrapped content {css}", "display:flex;width:200px;height:120px;" + START,
         [picture(48, 24, css), ("display:flex;flex-wrap:wrap", [content(90, 20), content(90, 20), content(90, 20)])])
    case(f"picture in a short column {css}", "display:flex;flex-direction:column;width:200px;height:60px;" + START, [picture(60, 30, css), content(50, 50)])
for css in ["min-width:90px", "min-width:20%", "max-width:20px", "max-height:20px", "min-height:90px"]:
    case(f"growing pictures {css}", "display:flex;width:300px;height:120px;" + START, [picture(30, 60, css + ";flex-grow:1"), picture(60, 60, "flex-grow:1")])
case("limited picture in a short column", "display:flex;flex-direction:column;width:200px;height:50px;" + START, [picture(30, 60, "min-height:0;max-height:50%"), box(20, 40)])
for css in ["max-height:50%;height:90px;flex-grow:1", "min-width:30px;max-width:50%;height:40px", "width:20px"]:
    case(f"picture with a percent basis {css}", "display:flex;flex-direction:column;width:100px;" + START, [picture(30, 60, css + ";flex-basis:40%"), picture(200, 200, css + ";flex-basis:40%")])
for css in ["left:10px;top:5px", "right:0;bottom:0;width:50%", "top:0;height:50%", "left:0;max-width:20px"]:
    case(f"absolute picture {css}", "position:relative;width:300px;height:200px", [picture(40, 20, "position:absolute;" + css)])

FR, FR2 = "minmax(0,1fr)", "minmax(0,2fr)"
FOUR = [content(20, 10), content(50, 30), content(35, 20), content(10, 15)]
for name, columns in {
    "fixed": "40px 80px", "percent": "25% 50%", "fractions": f"{FR} {FR2}", "half a fraction": "minmax(0,0.5fr)",
    "fixed and fraction": f"60px {FR}", "smallest": "min-content min-content", "largest": "max-content max-content",
    "automatic": "auto auto", "automatic and fraction": f"auto {FR}", "smallest and automatic": "min-content auto",
    "all kinds": f"30px 10% min-content max-content auto {FR}", "one": "100px", "none": "none", "too wide": "200px 200px",
}.items():
    case(f"grid columns {name}", f"display:grid;grid-template-columns:{columns}", FOUR + [words(7, 20, 8)])
    case(f"grid columns {name}, gaps", f"display:grid;grid-template-columns:{columns};gap:6px 9px;width:220px;padding:5px", FOUR + [words(5, 20, 8)])
    case(f"grid columns {name}, fit width", "display:flex;width:260px;align-items:flex-start", [(f"display:grid;grid-template-columns:{columns};gap:4px", FOUR + [words(7, 20, 8)])])
    rows = columns.replace("200px", "150px")
    case(f"grid rows {name}", f"display:grid;grid-template-columns:{FR} {FR};grid-template-rows:{rows}", FOUR + [words(20, 20, 8)])
    case(f"grid rows {name}, fixed height", f"display:grid;grid-template-columns:{FR} {FR};grid-template-rows:{rows};height:170px;gap:3px", FOUR + [words(20, 20, 8), content(9, 9)])
for j in ALIGN + ["stretch"]:
    case(f"grid justify {j}", f"display:grid;grid-template-columns:40px auto;justify-content:{j};width:200px;gap:5px", FOUR)
    case(f"grid justify fixed {j}", f"display:grid;grid-template-columns:40px 60px 20px;justify-content:{j};width:200px", FOUR)
    case(f"grid justify overflow {j}", f"display:grid;grid-template-columns:80px 60px;justify-content:{j};width:100px", FOUR)
    case(f"grid content {j}", f"display:grid;grid-template-columns:{FR} {FR};align-content:{j};height:150px;gap:5px", FOUR)
for a in ["flex-start", "flex-end", "center", "stretch"]:
    case(f"grid items {a}", f"display:grid;grid-template-columns:{FR} 100px;align-items:{a};grid-template-rows:60px 50px", [content(20, 10), box(30, 20), content(35, 20, "margin:3px 4px 5px 6px"), content(10, 15, "align-self:center")])
for name, items in {
    "spans": [content(20, 10, "grid-column:span 2"), content(90, 10), content(30, 10, "grid-row:span 2"), content(20, 45), content(20, 10, "grid-column:span 3")],
    "wide spans leave holes": [content(20, 10), content(20, 10, "grid-column:span 3"), content(20, 10), content(20, 10, "grid-column:span 2"), content(5, 5)],
    "starts": [content(20, 10, "grid-column:2"), content(20, 10, "grid-column:1"), content(20, 10, "grid-column:3"), content(20, 10, "grid-column:3"), content(20, 10)],
    "rows": [content(20, 10, "grid-row:2"), content(20, 10), content(20, 10, "grid-row:2"), content(20, 10, "grid-row:1"), content(20, 10)],
    "cells": [content(20, 10, "grid-column:2;grid-row:1"), content(20, 10), content(20, 10), content(20, 10, "grid-column:1 / span 2;grid-row:3"), content(20, 10)],
    "cell given later": [content(20, 10, "grid-row:1"), content(20, 10, "grid-column:1;grid-row:1"), content(20, 10, "grid-row:1"), content(20, 10)],
    "whole width": [content(20, 10), content(20, 10, "grid-column:1 / -1"), content(20, 10)],
    "start beyond the grid": [content(20, 10, "grid-column:5"), content(20, 10), content(20, 10)],
    "span beyond the grid": [content(20, 10, "grid-column:span 5"), content(20, 10), content(20, 10)],
    "from the end": [content(20, 10, "grid-column:-2"), content(20, 10), content(20, 10)],
    "tall items": [content(20, 60, "grid-row:span 3"), content(20, 10), content(20, 10), content(20, 10), content(20, 10), content(20, 10, "grid-row:span 2"), content(20, 10)],
    "hidden and absolute": [content(20, 10), content(20, 10, "display:none"), content(20, 10, "position:absolute"), content(20, 10), content(30, 10, "position:absolute;right:3px;bottom:2px")],
}.items():
    for columns in ["50px 60px 70px", f"{FR} auto max-content", "auto auto auto"]:
        case(f"grid {name} in {columns}", f"display:grid;grid-template-columns:{columns};gap:3px 5px;width:250px;padding:4px;border:1px solid", items)
for columns in ["auto auto", "min-content auto", "max-content min-content", "min-content 30px", f"auto {FR}", "auto 30px auto", "max-content auto"]:
    case(f"grid span shares width of {columns}", f"display:grid;grid-template-columns:{columns};justify-content:flex-start", [content(15, 10), content(20, 10), words(6, 25, 10, "grid-column:span 2")])
    case(f"grid spans share width of {columns}", f"display:grid;grid-template-columns:{columns};width:100px", [words(3, 15, 10), words(8, 20, 5, "grid-column:span 2"), content(120, 10, "grid-column:1 / -1")])
case("grid tall item over rows", f"display:grid;grid-template-columns:{FR} {FR};grid-template-rows:min-content auto max-content", [content(20, 100, "grid-row:span 3"), content(20, 10), content(20, 20), content(20, 15)])
for limits in ["min-height:150px", "max-height:40px", "height:100px"]:
    for rows in ["auto auto", f"{FR} {FR2}", f"30px {FR}"]:
        case(f"grid rows {rows} with {limits}", f"display:grid;grid-template-rows:{rows};{limits}", [content(20, 20), content(20, 30)])
        case(f"grid percent in rows {rows} with {limits}", f"display:grid;grid-template-rows:{rows};{limits}", [("", [("height:50%;width:50%", [content(5, 5)])]), content(20, 30, "height:50%")])
case("grid item sizes", f"display:grid;grid-template-columns:{FR} {FR} {FR}", [box(20, 10, "margin:auto"), content(20, 10, "width:50%"), content(20, 10, "max-width:30px"), content(20, 10, "min-width:140px"), content(20, 10, "padding:5%"), content(20, 10, "margin:0 0 0 auto")])
case("grid clipped items", "display:grid;grid-template-columns:auto auto;width:100px", [content(80, 10, "overflow:hidden"), content(80, 10), words(5, 30, 10, "overflow:hidden"), words(5, 30, 10)])
case("grid minimum sizes", "display:grid;grid-template-columns:auto auto;width:100px", [content(80, 10, "min-width:20px"), content(80, 10, "width:90px"), content(80, 10, "width:50%"), content(20, 10, "min-width:0")])
case("grid relative inset", "display:grid;grid-template-columns:50px 50px", [content(20, 10, "left:5px;top:10%"), content(20, 10, "right:5px")])
case("grid empty", "display:grid;grid-template-columns:50px 50px;grid-template-rows:20px 30px;gap:5px;padding:2px;position:absolute", [])
case("grid of grids", f"display:grid;grid-template-columns:auto {FR};gap:8px", [
    ("display:grid;grid-template-columns:auto auto;gap:2px", [content(20, 10), content(30, 10), words(4, 20, 10, "grid-column:span 2")]),
    ("display:flex;gap:4px", [("display:grid;flex:1 1 0", [content(30, 10)]), ("display:grid;grid-template-columns:min-content", [words(3, 25, 10)])]),
    ("display:flex;flex-direction:column;grid-column:1 / -1", [content(10, 10, "flex-grow:1"), content(10, 10)]),
])
for a in ["flex-start", "center", "flex-end"]:
    case(f"grid absolute without insets {a}", f"display:grid;grid-template-columns:50px 50px;height:90px;padding:5px;align-items:{a}", [content(20, 10), content(20, 10, "position:absolute"), content(20, 10, "position:absolute;left:9px")])
case("grid rows given beside high items", "display:grid;grid-template-columns:40px 40px 40px", [content(20, 10, "grid-row:2"), content(20, 10, "grid-row:1 / span 3"), content(20, 10, "grid-row:2 / span 2"), content(20, 10, "grid-row:3"), content(20, 10), content(20, 10, "grid-column:2"), content(20, 10)])
PLACES = ["grid-row:3", "grid-column:2", "grid-column:2 / span 1;grid-row:1 / span 2", "grid-column:1 / -1", "grid-column:-2;grid-row:-2 / span 1", "grid-column:9;grid-row:4 / span 9", "grid-column:span 2;grid-row:span 2", "grid-column:3;grid-row:2 / -1", "grid-column:-9 / span 8", "grid-column:3 / -1"]
for k, place in enumerate(PLACES):
    for name, css in {"at a corner": "left:3px;top:4px;", "stretched": "left:1px;right:2px;top:3px;bottom:4px;", "percent": "right:10%;bottom:10%;width:50%;height:50%;", "without insets": "", "sized": "right:0;bottom:0;"}.items():
        for grid, tracks in {"set": "width:200px;height:150px;justify-content:space-between;align-content:center;", "auto": "width:150px;"}.items():
            if "span 2;" in place and name == "without insets":
                continue
            case(f"grid area {k} {name} {grid}", f"display:grid;grid-template-columns:40px 50px;grid-template-rows:30px 20px;gap:4px 6px;padding:5px 7px;{tracks}",
                 [content(20, 10), content(20, 10), content(20, 10), content(20, 10), content(20, 10), content(12, 8, "position:absolute;" + css + place)])
case("grid pictures", f"display:grid;grid-template-columns:auto {FR};width:200px", [picture(40, 20), picture(60, 30, "width:100%"), picture(300, 100, "max-width:100%"), picture(30, 60, "height:20px")])


def render(node):
    css, children = node
    natural = re.search(r";?--natural:(\S+) (\S+)", css)
    if natural:
        svg = f"<svg xmlns='http://www.w3.org/2000/svg' width='{natural[1]}' height='{natural[2]}'/>"
        return f'<img style="{html.escape(css.replace(natural[0], ""))}" src="data:image/svg+xml,{html.escape(svg)}">'
    text = re.search(r";?--words:(\S+) (\S+) (\S+)", css)
    if text:
        word = f'<i style="display:inline-block;vertical-align:top;width:{text[2]}px;height:{text[3]}px"></i>'
        return f'<div style="font-size:0;line-height:0;{html.escape(css.replace(text[0], ""))}">{word * int(text[1])}</div>'
    match = re.search(r";?--content:(\S+) (\S+)", css)
    inner = "".join(render(c) for c in children)
    if match:
        css = css.replace(match[0], "")
        inner = f'<i style="display:block;width:{match[1]}px;height:{match[2]}px"></i>'
    return f'<div style="{html.escape(css)}">{inner}</div>'


def encode(node):
    css, children = node
    return {"css": css.strip(";"), **({"children": [encode(c) for c in children]} if children else {})}


PAGE = """<!DOCTYPE html><style>
body {{ margin: 0 }} section {{ position: absolute; left: 0; top: 0 }}
div, img {{ box-sizing: border-box; position: relative }} img {{ display: block }} i {{ flex: none }}
</style>{}<pre id=out></pre><script>
onload = () => out.textContent = JSON.stringify([...document.querySelectorAll("section")].map(s => {{
  const o = s.getBoundingClientRect();
  return [...s.querySelectorAll("div, img")].map(e => {{
    const r = e.getBoundingClientRect();
    return r.width || r.height || e.offsetParent ? [r.x - o.x, r.y - o.y, r.width, r.height] : [0, 0, 0, 0];
  }});
}}))</script>"""


def main():
    names = [c["name"] for c in CASES]
    assert len(set(names)) == len(names), "case names must be unique"
    page = PAGE.format("".join(
        f'<section style="width:{c["width"]}px;height:{c["height"]}px">{render(c["tree"])}</section>' for c in CASES))
    with tempfile.TemporaryDirectory() as folder:
        path = os.path.join(folder, "cases.html")
        with open(path, "w") as f:
            f.write(page)
        dom = subprocess.run(
            [CHROME, "--headless=new", "--disable-gpu", f"--user-data-dir={folder}/profile", "--dump-dom", "file://" + path],
            capture_output=True, text=True, check=True, timeout=60).stdout
    boxes = json.loads(html.unescape(re.search(r'<pre id="out">(.*?)</pre>', dom, re.S)[1]))
    assert len(boxes) == len(CASES)
    with open(os.path.join(HERE, "cases.json"), "w") as f:
        f.write("[\n" + ",\n".join(
            json.dumps({**c, "tree": encode(c["tree"]), "boxes": [[round(v, 3) for v in b] for b in bs]})
            for c, bs in zip(CASES, boxes)) + "\n]\n")
    print(len(CASES), "cases")


if __name__ == "__main__":
    main()
