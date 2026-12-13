import {decodeItermImage, MAX_ITERM_OSC_CHARS} from "./iterm-image.mjs";

// iTerm2 multipart images, as emitted by its current imgcat. No tmux
// passthrough, downloads, filesystem access, response protocol or URLs.
// https://iterm2.com/documentation-images.html
const START = "MultipartFile=", PART = "FilePart=", END = "FileEnd";
const MAX_PARTS = 1024; // The official imgcat currently sends 200 characters per part.
const MAX_METADATA = 1018; // Leave room for File= and ':' in the legacy header.

export class ItermMultipart {
  #transfer = null;

  reset() { this.#transfer = null; }

  /** Receives the body after '1337;', without BEL or ST. Returns an image only at FileEnd. */
  record(body) {
    if(typeof body!=="string"||body.length>MAX_ITERM_OSC_CHARS){this.reset();return null;}
    if(body.startsWith(START)){
      // Refuse reentry, even if the new record is itself a valid start.
      if(this.#transfer){this.reset();return null;}
      const metadata=body.slice(START.length);
      if(metadata.length>MAX_METADATA||!metadata||/[^\x21-\x7e]|:/.test(metadata))return null;
      const inline=metadata.split(";").filter(arg=>arg.startsWith("inline="));
      if(inline.length!==1||inline[0]!=="inline=1")return null;
      // The final single-image parser still checks every argument and image structure.
      // Account for the legacy prefix and colon in our total reservation here.
      this.#transfer={metadata,parts:[],length:0,pads:0};
      return null;
    }
    const transfer=this.#transfer;
    if(!transfer)return null;
    if(body===END){
      this.reset();
      if(!transfer.parts.length)return null;
      return decodeItermImage("File="+transfer.metadata+":"+transfer.parts.join(""));
    }
    if(!body.startsWith(PART)){this.reset();return null;}
    const part=body.slice(PART.length);
    const pads=part.endsWith("==")?2:part.endsWith("=")?1:0;
    if(transfer.parts.length===MAX_PARTS||
        transfer.length+part.length+transfer.metadata.length+6>MAX_ITERM_OSC_CHARS||
        !part||transfer.pads&&part.length!==pads||transfer.pads+pads>2||
        !/^[A-Za-z0-9+/]*={0,2}$/.test(part)||/[^\x21-\x7e]/.test(part)){
      this.reset();
      return null;
    }
    transfer.parts.push(part);
    transfer.length+=part.length;
    transfer.pads+=pads;
    return null;
  }
}
