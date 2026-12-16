import assert from "node:assert/strict";
import {ItermMultipart} from "./iterm-multipart.mjs";
import {MAX_ITERM_OSC_CHARS} from "./iterm-image.mjs";

// Official imgcat's default multipart records for a generated 2×1 static PNG:
// local filename omitted from the witness; no downloads needed for this test.
// https://iterm2.com/utilities/imgcat, pinned SHA-256 b4ffcbb836fbf66d416f0389a22705e3076c51bf71daa6ddbdb3d7fc62e1e26e.
const start="MultipartFile=inline=1;size=71;width=40%;height=16px;preserveAspectRatio=0;type=image/png";
const data="iVBORw0KGgoAAAANSUhEUgAAAAIAAAABCAYAAAD0In+KAAAADklEQVR4nGP4z8AAQvUAD3kDfRVnCwAAAAAASUVORK5CYII=";
const end="FileEnd", part=s=>"FilePart="+s;
const assembler=new ItermMultipart();
function exact(chunks) {
  assert.equal(assembler.record(start),null);
  for(const chunk of chunks)assert.equal(assembler.record(part(chunk)),null);
  const image=assembler.record(end);
  assert.deepEqual([image.width,image.height,image.displayWidth,image.displayHeight,image.preserveAspectRatio],
    [2,1,{value:40,unit:"%"},{value:16,unit:"px"},false]);
  assert.deepEqual(Buffer.from(image.bytes),Buffer.from(data,"base64"));
  assert.equal(assembler.record(end),null,"cannot replay FileEnd");
}
exact([data]);
exact([data.slice(0,13),data.slice(13,58),data.slice(58,-1),data.slice(-1)]);
function reject(mid,header=start) {
  assert.equal(assembler.record(header),null);
  for(const record of mid)assert.equal(assembler.record(record),null);
  assert.equal(assembler.record(end),null);
  exact([data]); // A subsequent valid transaction is unaffected.
}
reject([]);
reject([part(data),part("AAAA")]); // Padding only at end of combined base64.
reject([part(data),start,part(data)]); // Duplicate start cannot inherit any data.
reject([part(data.slice(0,15)),part("@@@A"),part(data.slice(15))]);
reject([part(data), "SetUserVar=user=AAAA"]); // another OSC 1337 record cancels the transfer
reject([part(data), "File=inline=1:"+data]); // cannot complete the prior transfer
reject([part(data), "FileEnd=anything"]);
reject([part(data+"\n")]);
reject([part(data.slice(0,-1))]); // noncanonical combined base64
reject([part(data.replace(/I=$/,"J="))]); // noncanonical pad bits
reject([part(data)],"MultipartFile=inline=0");
reject([part(data)],"MultipartFile=name=YQ==");
reject([part(data)],start+";inline=1");
reject([part(data)],start+";extra=anything");
reject([part(data)],start+";name="+"A".repeat(1024));
reject([part(data+"A".repeat(MAX_ITERM_OSC_CHARS))]);
reject([part("A".repeat(100000)),part("A".repeat(100000))]); // individual records both fit
reject(Array(1025).fill(part("A")));
assert.equal(assembler.record(start),null);
assert.equal(assembler.record(part(data)),null);
assembler.reset();
assert.equal(assembler.record(end),null,"transport reset drops a complete uncommitted payload");
exact([data]);
console.log("APKC_ITERM_MULTIPART_AUTHORED_OFFICIAL_RECORDS_RECOVERY_AND_BOUNDS_OK");
