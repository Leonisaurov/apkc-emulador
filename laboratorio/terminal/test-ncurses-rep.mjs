import assert from "node:assert/strict";
import {spawnSync} from "node:child_process";
import {TerminalModel} from "./model.mjs";

// Capture the escape bytes from the installed ncurses xterm terminfo, not a
// hand-coded CSI fixture. Exit before restoring the alternate screen.
const capture=spawnSync("python3",["-c",`
import curses, os, sys
screen = curses.initscr()
try:
    screen.addstr(0, 0, "X" * 38 + "done")
    screen.refresh()
    sys.stdout.flush()
finally:
    os._exit(0 if sys.exc_info()[0] is None else 1)
`],{env:{...process.env,TERM:"xterm",LC_ALL:"C",COLUMNS:"80",LINES:"24"}});
assert.equal(capture.status,0,String(capture.error??capture.stderr));
assert.ok(capture.stdout.includes(Buffer.from("X\x1b[37b")),"ncurses must emit terminfo REP");
const model=new TerminalModel();
for(const byte of capture.stdout)model.write(Uint8Array.of(byte));
model.finish();
assert.equal(model.screen.grid[0].map(c=>c.ch).join(""),"X".repeat(38)+"done"+" ".repeat(38));
console.log("APKC_TERMINAL_REAL_NCURSES_XTERM_REP_OK");
