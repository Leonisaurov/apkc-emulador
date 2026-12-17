import assert from "node:assert/strict";
import {spawnSync} from "node:child_process";

// ncurses in a UTF-8 locale retains the format separators in its output,
// while accounting for only the four visible cells in the virtual screen.
export function ncursesZeroWidthFixture(){
  const capture=spawnSync("python3",["-c",String.raw`
import curses, os, sys
screen=curses.initscr()
screen.addstr(0,0,"A\u200bB\u2060C\ufeffD")
print(*screen.getyx(),file=sys.stderr,flush=True)
screen.refresh()
os._exit(0)
`],{env:{...process.env,TERM:"xterm",LC_ALL:"C.UTF-8",LINES:"24",COLUMNS:"80"},
    timeout:3000,maxBuffer:8192});
  assert.equal(capture.status,0,String(capture.error??capture.stderr));
  assert.equal(capture.stderr.toString().trim(),"0 4","real ncurses advances four cells");
  assert.ok(capture.stdout.includes(Buffer.from("A\u200bB\u2060C\ufeffD")));
  return capture.stdout;
}
