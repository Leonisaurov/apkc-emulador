import assert from "node:assert/strict";
import {spawnSync} from "node:child_process";
import {TerminalModel} from "./model.mjs";

// Capture actual ncurses xterm output, without a browser, guest, or external app.
// Snapshot after refresh and before endwin restores the normal screen.
const capture=spawnSync("python3",["-c",`
import curses, sys
screen = curses.initscr()
try:
    screen.addch(0, 0, curses.ACS_ULCORNER)
    screen.hline(0, 1, curses.ACS_HLINE, 3)
    screen.addch(0, 4, curses.ACS_URCORNER)
    screen.addch(1, 0, curses.ACS_VLINE)
    screen.addstr(1, 1, "abc")
    screen.addch(1, 4, curses.ACS_VLINE)
    screen.addch(2, 0, curses.ACS_LLCORNER)
    screen.hline(2, 1, curses.ACS_HLINE, 3)
    screen.addch(2, 4, curses.ACS_LRCORNER)
    screen.refresh()
    sys.stdout.flush()
finally:
    import os
    os._exit(0 if sys.exc_info()[0] is None else 1)
`],{env:{...process.env,TERM:"xterm",LC_ALL:"C",COLUMNS:"80",LINES:"24"}});
assert.equal(capture.status,0,String(capture.error??capture.stderr));
assert.ok(capture.stdout.includes(Buffer.from("\x1b(0")),"ncurses must emit ACS designation, not Unicode");
const model=new TerminalModel();
for(const byte of capture.stdout)model.write(Uint8Array.of(byte));
model.finish();
assert.deepEqual(model.screen.grid.slice(0,3).map(r=>r.slice(0,5).map(c=>c.ch).join("")),
  ["┌───┐","│abc│","└───┘"]);
console.log("APKC_TERMINAL_REAL_NCURSES_XTERM_ACS_OK");
