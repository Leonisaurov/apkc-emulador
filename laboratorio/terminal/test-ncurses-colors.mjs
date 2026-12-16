import assert from "node:assert/strict";
import {spawnSync} from "node:child_process";
import {TerminalModel} from "./model.mjs";

// The system's actual ncurses/terminfo decides the xterm-256color byte stream.
const capture=spawnSync("python3",["-c",`
import curses, os, sys
screen = curses.initscr()
try:
    curses.start_color()
    curses.use_default_colors()
    curses.init_pair(1, 196, 25)
    curses.init_pair(2, 232, 255)
    curses.init_pair(3, -1, 16)
    screen.addstr(0,0,"hot",curses.color_pair(1))
    screen.addstr(0,3,"gray",curses.color_pair(2))
    screen.addstr(0,7,"bg",curses.color_pair(3))
    screen.addstr(0,9,"done")
    screen.refresh()
    sys.stdout.flush()
finally:
    os._exit(0 if sys.exc_info()[0] is None else 1)
`],{env:{...process.env,TERM:"xterm-256color",LC_ALL:"C",COLUMNS:"80",LINES:"24"}});
assert.equal(capture.status,0,String(capture.error??capture.stderr));
const raw=capture.stdout.toString();
for(const [side,n] of [[38,196],[48,25],[38,232],[48,255],[48,16]])
  assert.ok(raw.includes(`\x1b[${side};5;${n}m`),`missing ncurses color ${side}/${n}`);
const model=new TerminalModel();
for(const byte of capture.stdout)model.write(Uint8Array.of(byte));
model.finish();
const row=model.screen.grid[0].slice(0,13);
assert.equal(row.map(c=>c.ch).join(""),"hotgraybgdone");
assert.deepEqual(row.map(c=>[c.fg,c.bg]),[
  ...Array(3).fill([196,25]),...Array(4).fill([232,255]),
  ...Array(2).fill([-1,16]),...Array(4).fill([-1,-1]),
]);
console.log("APKC_TERMINAL_REAL_NCURSES_XTERM_INDEXED_COLORS_OK");
