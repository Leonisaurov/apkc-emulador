import assert from "node:assert/strict";
import {TerminalModel} from "./model.mjs";
import {SIXEL_MAX_BYTES} from "./sixel.mjs";
const enc=new TextEncoder(), model=new TerminalModel(24,12);
const write=s=>model.write(enc.encode(s));
const small='\x1bP7;1q"1;1;2;2#2;2;100;0;0@@\x1b\\';
const kitty='\x1b_Ga=T,f=24,s=1,v=1,q=2;AQID\x1b\\';
write("\x1b[2;3H");
for(const ch of small)write(ch);
assert.deepEqual(model.screen.images.map(i=>[i.x,i.y,i.width,i.height]),[[2,1,2,2]]);
write("\x1b[12;1H\n");
assert.deepEqual(model.screen.images.map(i=>i.y),[0]);
write("\x1b[?1049h");assert.equal(model.screen.images.length,0);
write(kitty);
write("TEXT");assert.equal(model.screen.images.length,1,"Kitty image survives ordinary text");
write("\x1b[2J");assert.equal(model.screen.images.length,0);
write("\x1b[?1049l");assert.equal(model.screen.images.length,1);
write("\x1b[1;3H@");assert.equal(model.screen.images.length,0,"Text erases an overlapping SIXEL deposit");
write("\x1bP7;1q");
for(let i=0;i<=SIXEL_MAX_BYTES;i+=4096)write("@".repeat(4096));
write("\x1b\\SAFE");
assert.equal(model.screen.images.length,0,"an oversized control is discarded in full");
assert.ok(model.screen.grid[0].some(cell=>cell.ch==="S"),"prints following ordinary text");
write(small.repeat(12));assert.equal(model.screen.images.length,4);
write("\x1bc");assert.equal(model.screen.images.length,0);
write("\x1b]1337;File=inline=0:YmFk\x07\x1b]1337;MultipartFile=inline=1\x07");
write("\x1b_Ga=T,t=f,f=24,s=1,v=1;L3RtcA==\x1b\\");
assert.equal(model.screen.images.length,0);
write(small.slice(0,-1));model.finish();assert.equal(model.screen.images.length,0,"truncated escape never paints");
// CAN/SUB cancel a record rather than making it eat following ordinary output.
const osc=s=>"\x1b]1337;"+s+"\x07";
const apc=s=>"\x1b_G"+s+"\x1b\\";
const image64="iVBORw0KGgoAAAANSUhEUgAAAAIAAAABCAYAAAD0In+KAAAADklEQVR4nGP4z8AAQvUAD3kDfRVnCwAAAAAASUVORK5CYII=";
for(const cancel of ["\x18","\x1a"]){
  for(const opening of ["\x1bP7;1q@@","\x1b^ignore","\x1b[31","\x1b(",small.slice(0,-1)]){
    const m=new TerminalModel(16,2), feed=s=>m.write(enc.encode(s));
    feed(opening);feed(cancel);feed("LISTO");
    assert.equal(m.screen.grid[0].slice(0,5).map(c=>c.ch).join(""),"LISTO", "cannot swallow text after a cancel");
    assert.equal(m.screen.images.length,0);
    feed(small);assert.equal(m.screen.images.length,1,"SIXEL resumes on next valid record");
  }
  const m=new TerminalModel(16,2), feed=s=>m.write(enc.encode(s));
  feed(osc("MultipartFile=inline=1;size=71"));
  feed(osc("FilePart="+image64));
  feed("\x1b]1337;FileEnd");feed(cancel);feed("L");
  feed(osc("FileEnd"));assert.equal(m.screen.images.length,0,"cancelled OSC cannot commit pending parts");
  feed("\x1b[2;1H");feed(osc("File=inline=1:"+image64));assert.equal(m.screen.images.length,1);feed("\x1b[1;2H");
  feed(apc("a=T,f=24,s=2,v=1,m=1;AQID"));
  feed("\x1b_Gm=0;BAUG");feed(cancel);feed("R");
  feed(apc("m=0;BAUG"));assert.equal(m.screen.images.length,1,"cancelled APC cannot commit pending parts");
  assert.equal(m.screen.grid[0].slice(0,2).map(c=>c.ch).join(""),"LR");
  feed(kitty);assert.equal(m.screen.images.length,2,"fresh Kitty record can render");
}
console.log("APKC_TERMINAL_IMAGE_STREAM_LIMITS_ERASE_SCROLL_AND_SCREEN_ISOLATION_OK");

const across=new TerminalModel(8,5), feedAcross=s=>across.write(enc.encode(s));
feedAcross("\x1b[1;1H"+small+"\x1b[2;1H"+small+"\x1b[2;4H"+small+"\x1b[3;8H"+kitty);
assert.deepEqual(across.screen.images.map(i=>[i.x,i.y]),[[0,0],[0,1],[3,1],[7,2]]);
feedAcross("\x1b[2;3r\x1b[2 @");
assert.deepEqual(across.screen.images.map(i=>[i.x,i.y]),[[0,0],[1,1],[5,2]]);
feedAcross("\x1b[3 A");
assert.deepEqual(across.screen.images.map(i=>[i.x,i.y]),[[0,0],[4,1]]);
console.log("APKC_TERMINAL_HORIZONTAL_SCROLL_IMAGES_MOVE_OR_DROP_ON_CLIP_OK");

const wide=new TerminalModel(8,3), feedWide=s=>wide.write(enc.encode(s));
feedWide("\x1b[1;2H"+small+"\x1b[1;4H"+small+"\x1b[1;1H漢");
assert.deepEqual(wide.screen.images.map(i=>i.x),[3],"wide text clears an image in the second cell only if it overlaps");
feedWide("\x1b[1;4H漢\x1b[1;5H"+small+"\x1b[1;4H\x1b[P");
assert.deepEqual(wide.screen.grid[0].slice(3,5).map(c=>c.ch),[" "," "]);
assert.equal(wide.screen.images.length,0);
console.log("APKC_TERMINAL_WIDE_TEXT_IMAGE_SECOND_CELL_OVERLAP_OK");

const deletion=new TerminalModel(8,4),feedDelete=s=>deletion.write(enc.encode(s));
const pngOsc=osc("File=inline=1:"+image64);
feedDelete("\x1b[1;1H"+kitty+"\x1b[1;2H"+pngOsc+kitty+"\x1b[2;2H"+kitty);
assert.deepEqual(deletion.screen.images.map(i=>[i.protocol,i.x,i.y]),[
  ["apc",0,0],["osc",1,0],["apc",1,0],["apc",1,1]
]);
feedDelete(apc("a=d,d=p,x=2,y=1;"));
assert.deepEqual(deletion.screen.images.filter(i=>i.protocol==="apc").map(i=>[i.x,i.y]),[[0,0],[1,1]]);
for(const malformed of ["a=d,d=a,data=1","a=d,d=a;garbage","a=d,d=i,i=1","a=d,d=p,x=0,y=1","a=d,d=a,d=c"])
  feedDelete(apc(malformed));
assert.equal(deletion.screen.images.length,3);
feedDelete("\x1b[3;3H"+small+"\x1b[2;2H"+apc("q=2,d=C,a=d"));
assert.deepEqual(deletion.screen.images.filter(i=>i.protocol==="apc").map(i=>[i.x,i.y]),[[0,0]]);
feedDelete("\x1b[?1049h"+kitty+apc("a=d")+"\x1b[?1049l");
assert.deepEqual(deletion.screen.images.map(i=>i.protocol),["apc","osc","sixel"]);
feedDelete(apc("a=T,t=d,f=24,s=2,v=1,m=1;AQID")+apc("a=d,d=A")+"\x1b_Gm=0;BAUG\x1b\\");
assert.deepEqual(deletion.screen.images.map(i=>i.protocol),["osc","sixel"]);
feedDelete(kitty+(apc("a=d,d=p,x=8,y=4")).repeat(8)+apc("a=d"));
assert.equal(deletion.screen.images.length,3,"deletion work is bounded independently per input chunk");
feedDelete(apc("a=d"));
assert.deepEqual(deletion.screen.images.map(i=>i.protocol),["osc","sixel"]);
console.log("APKC_KITTY_VISIBLE_DELETE_A_C_P_TRANSFER_AND_PROTOCOL_ISOLATION_OK");

for(const image of [small,pngOsc])for(const [command,column,imageColumn] of [["\x1b[X",2,3],["\x1b[X",3,2],
    ["\x1b[K",3,2],["\x1b[1K",2,3],["\x1b[J",3,2],["\x1b[1J",2,3],
    ["\x1b[@",3,2],["\x1b[P",3,2]]){
  const m=new TerminalModel(8,3),feed=s=>m.write(enc.encode(s));
  feed("\x1b[2;2H漢\x1b[1;7H"+small+"\x1b[2;"+imageColumn+"H"+image+kitty);
  feed("\x1b[2;"+column+"H"+command);
  assert.deepEqual(m.screen.grid[1].slice(1,3).map(c=>c.ch),[" "," "]);
  const surviving=m.screen.images.map(i=>[i.protocol,i.x,i.y]);
  // EL/ED backward erase does not affect the unselected row; ED backward does.
  const expected=command==="\x1b[1J"?[]:[["sixel",6,0]];
  assert.deepEqual(surviving,[...expected,["apc",imageColumn-1,1]],
    "an erased wide-text partner removes only overlapping text-coupled graphics");
}
console.log("APKC_TERMINAL_ERASE_CONSUMES_WIDE_GLYPH_GRAPHICS_ON_BOTH_EDGES_OK");

// Margin scrolling keeps independent pane images, moves contained images
// and discards placements crossing a boundary rather than slicing pixels.
{
  const m=new TerminalModel(12,6),feed=s=>m.write(enc.encode(s));
  const crossing='\x1bPq"1;1;16;2#2;2;100;0;0!16@\x1b\\';
  feed("\x1b[3;1H"+small+"\x1b[3;4H"+small+"\x1b[3;8H"+crossing+"\x1b[3;11H"+small);
  assert.deepEqual(m.screen.images.map(i=>[i.x,i.y,i.width]),[[0,2,2],[3,2,2],[7,2,16],[10,2,2]]);
  feed("\x1b[?69h\x1b[3;8s\x1b[2;5r\x1b[S");
  assert.deepEqual(m.screen.images.map(i=>[i.x,i.y]),[[0,2],[3,1],[10,2]]);
  feed("\x1b[1 A");assert.deepEqual(m.screen.images.map(i=>[i.x,i.y]),[[0,2],[4,1],[10,2]]);
  feed("\x1b[3 @");assert.deepEqual(m.screen.images.map(i=>[i.x,i.y]),[[0,2],[10,2]]);
  assert.deepEqual(m.previousOutput(),[]);
  console.log("APKC_TERMINAL_HORIZONTAL_MARGIN_IMAGES_ISOLATION_OK");
}

// Kitty cell placement uses virtual cell metrics and participates in the
// same footprint checks as every other image, even if the raster is tiny.
{
  const m=new TerminalModel(12,6),feed=s=>m.write(enc.encode(s));
  const sized=apc("a=T,f=24,s=2,v=1,c=3,r=2,C=1;AQIDBAUG");
  feed("\x1b[3;4H"+sized);
  assert.deepEqual(m.imageGeometry(m.screen.images[0]),{width:24,height:36});
  assert.deepEqual([m.screen.x,m.screen.y],[3,2],"no automatic cursor movement");
  feed("\x1b[?69h\x1b[3;8s\x1b[2;5r\x1b[S");
  assert.deepEqual(m.screen.images.map(i=>[i.x,i.y]),[[3,1]]);
  feed(apc("a=d,d=p,x=6,y=3;"));
  assert.equal(m.screen.images.length,0,"deletion reaches far corner of expanded footprint");
  // A 2x2 placement intersects the right pane boundary: drop, not split.
  feed("\x1b[3;8H"+sized+"\x1b[S");
  assert.equal(m.screen.images.length,0);
  feed("\x1b[?1049h\x1b[6;12H"+apc("a=T,f=24,s=2,v=1,c=512,r=512;AQIDBAUG"));
  assert.deepEqual(m.imageGeometry(m.screen.images[0]),{width:8,height:18});
  feed("\x1b[?1049l");
  assert.equal(m.screen.images.length,0);
  // One-axis sizing retains source aspect ratio, not cell aspect ratio.
  feed("\x1b[2;3H"+apc("a=T,f=24,s=2,v=1,r=2;AQIDBAUG"));
  assert.deepEqual(m.imageGeometry(m.screen.images[0]),{width:72,height:36});
}
console.log("APKC_KITTY_CELL_FOOTPRINT_SCROLL_DELETE_ISOLATION_OK");
{
  const m=new TerminalModel(12,6),feed=s=>m.write(enc.encode(s));
  // Moving left enlarges an aspect-preserved placement formerly clipped by
  // the right page edge. It must not spill below the vertical scroll region.
  feed("\x1b[4;11H"+apc("a=T,f=24,s=2,v=1,c=10;AQIDBAUG"));
  assert.deepEqual(m.imageGeometry(m.screen.images[0]),{width:16,height:8});
  feed("\x1b[2;4r\x1b[8 @");
  assert.equal(m.screen.images.length,0);
}
console.log("APKC_TERMINAL_IMAGE_SCROLL_GROWTH_CANNOT_ENTER_NEIGHBOUR_OK");
