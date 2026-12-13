import assert from "node:assert/strict";
import {terminalImageGeometry as size,MAX_TERMINAL_IMAGE_CSS_SIDE as CAP} from "./image-geometry.mjs";
const px=value=>({value,unit:"px"}), cells=value=>({value,unit:"cells"}), percent=value=>({value,unit:"%"});
const bounds={width:400,height:200,cellWidth:8,cellHeight:15};
const wide={width:100,height:50};
assert.deepEqual(size(wide,bounds),{width:100,height:50});
assert.deepEqual(size({...wide,displayWidth:percent(50)},bounds),{width:200,height:100});
assert.deepEqual(size({...wide,displayHeight:cells(4)},bounds),{width:120,height:60});
assert.deepEqual(size({...wide,displayWidth:cells(10),displayHeight:px(75)},bounds),{width:80,height:40});
assert.deepEqual(size({...wide,displayWidth:cells(10),displayHeight:px(75),preserveAspectRatio:false},bounds),{width:80,height:75});
assert.deepEqual(size({...wide,displayWidth:cells(10),preserveAspectRatio:false},bounds),{width:80,height:50});
const anchored={...bounds,width:110,height:70,percentWidth:400,percentHeight:200};
assert.deepEqual(size({...wide,displayWidth:percent(25)},anchored),{width:100,height:50});
assert.deepEqual(size({...wide,displayHeight:percent(25)},anchored),{width:100,height:50});
{const clipped=size({...wide,displayWidth:percent(75)},anchored);
assert.equal(clipped.width,110);assert.ok(Math.abs(clipped.height-55)<1e-10);}
assert.deepEqual(size({...wide,displayWidth:px(800),displayHeight:px(400)},bounds),{width:400,height:200});
assert.deepEqual(size({...wide,pixelAspect:[2,1]},bounds),{width:100,height:100});
assert.deepEqual(size({...wide,pixelAspect:[1,2]},bounds),{width:100,height:25});
assert.deepEqual(size({...wide,pixelAspect:[3,2]},bounds),{width:100,height:75});
const giant={width:4000,height:4000};
assert.deepEqual(size(giant,{width:1e20,height:1e20}),{width:CAP,height:CAP});
assert.deepEqual(size({width:4,height:4},{width:1.25,height:.5}),{width:.5,height:.5});
for(const invalid of [
  {},{width:0,height:5},{width:Infinity,height:5},{width:"100",height:5},{width:100,height:5.5},
  {...wide,pixelAspect:[2,0]},{...wide,pixelAspect:[1,4097]},{...wide,pixelAspect:[1,1,1]},
  {...wide,displayWidth:{value:10,unit:"vw"}},{...wide,displayWidth:px("4")},
  {...wide,displayWidth:percent(101)},{...wide,displayWidth:cells(0)},
]) assert.equal(size(invalid,bounds),null);
for(const invalid of [
  {},{...bounds,width:NaN},{...bounds,height:Infinity},{...bounds,height:0},{...bounds,percentWidth:Infinity},
])assert.equal(size({...wide,displayWidth:percent(40)},invalid),null);
assert.equal(size({...wide,displayWidth:cells(4)},{width:100,height:100}),null);
console.log("APKC_TERMINAL_IMAGE_GEOMETRY_ITERM_UNITS_ASPECT_SIXEL_BOUNDS_OK");
