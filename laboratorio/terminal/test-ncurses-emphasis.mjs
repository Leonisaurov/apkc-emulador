import assert from "node:assert/strict";
import {spawnSync} from "node:child_process";
import {TerminalModel} from "./model.mjs";

// Native ncurses decides which xterm-256color sequences represent each style.
const capture=spawnSync("python3",["-c",`
import curses, os, sys
screen = curses.initscr()
try:
    screen.addstr(0, 0, "under", curses.A_UNDERLINE)
    screen.addstr(0, 5, "/ital", curses.A_ITALIC)
    screen.addstr(0, 10, "/both", curses.A_UNDERLINE | curses.A_ITALIC)
    screen.addstr(0, 15, "/done")
    screen.refresh()
    sys.stdout.flush()
finally:
    os._exit(0 if sys.exc_info()[0] is None else 1)
`],{env:{...process.env,TERM:"xterm-256color",LC_ALL:"C",COLUMNS:"80",LINES:"24"}});
assert.equal(capture.status,0,String(capture.error??capture.stderr));
assert.match(capture.stdout.toString(),/\x1b\[(?:0;)?4m/);
assert.match(capture.stdout.toString(),/\x1b\[3m/);
const model=new TerminalModel();
for(const byte of capture.stdout)model.write(Uint8Array.of(byte));
model.finish();
const row=model.screen.grid[0].slice(0,20);
assert.equal(row.map(c=>c.ch).join(""),"under/ital/both/done");
assert.deepEqual(row.map(c=>[c.italic,c.underline]),[
  ...Array(5).fill([false,true]),...Array(5).fill([true,false]),
  ...Array(5).fill([true,true]),...Array(5).fill([false,false])
]);
console.log("APKC_TERMINAL_REAL_NCURSES_XTERM_EMPHASIS_OK");
