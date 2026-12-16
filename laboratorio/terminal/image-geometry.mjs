// iTerm2 units: https://iterm2.com/documentation-images.html
// DEC SIXEL Pan:Pad (vertical:horizontal):
// https://vt100.net/dec/ek-vt3xx-hr-002.pdf#page=107
// CSS geometry only. This never changes the decoded backing raster,
// consumes URLs or CSS strings, creates elements, or queries the page.
export const MAX_TERMINAL_IMAGE_CSS_SIDE = 2048;
const MAX_SOURCE_SIDE = 4096;
const positive = n => typeof n==="number" && Number.isFinite(n) && n>0;
const boundedInteger = (n, cap) => Number.isSafeInteger(n) && n>0 && n<=cap;

function displaySide(hint, cell, session) {
  if(hint==null)return null; // auto
  if(!boundedInteger(hint.value,MAX_SOURCE_SIDE))return NaN;
  switch(hint.unit) {
    case "px": return hint.value;
    case "cells": return positive(cell)?hint.value*cell:NaN;
    case "%": return hint.value<=100&&positive(session)?session*(hint.value/100):NaN;
    default: return NaN;
  }
}

/**
 * Bounds are CSS pixels available to the image from its anchor.
 * Optional percentWidth/percentHeight measure the whole visible session:
 * a percentage still uses the whole session when the anchor clips it.
 * Returns a positive finite numeric box, or null for unavailable geometry.
 */
export function terminalImageGeometry(image, bounds) {
  if(!boundedInteger(image?.width,MAX_SOURCE_SIDE)||!boundedInteger(image?.height,MAX_SOURCE_SIDE)||
      !positive(bounds?.width)||!positive(bounds?.height))return null;
  const maxW=Math.min(bounds.width,MAX_TERMINAL_IMAGE_CSS_SIDE);
  const maxH=Math.min(bounds.height,MAX_TERMINAL_IMAGE_CSS_SIDE);
  let sourceHeight=image.height;
  if(image.pixelAspect!=null){
    if(!Array.isArray(image.pixelAspect)||image.pixelAspect.length!==2)return null;
    const [vertical,horizontal]=image.pixelAspect;
    if(!boundedInteger(vertical,MAX_SOURCE_SIDE)||!boundedInteger(horizontal,MAX_SOURCE_SIDE))return null;
    sourceHeight*=vertical/horizontal;
  }
  const sourceWidth=image.width;
  const requestedWidth=displaySide(image.displayWidth,bounds.cellWidth,bounds.percentWidth??bounds.width);
  const requestedHeight=displaySide(image.displayHeight,bounds.cellHeight,bounds.percentHeight??bounds.height);
  if((requestedWidth!==null&&!positive(requestedWidth))||
      (requestedHeight!==null&&!positive(requestedHeight)))return null;

  if(image.preserveAspectRatio===false){
    // Stretch independently to the given box; an auto side remains native.
    return {width:Math.min(requestedWidth??sourceWidth,maxW),
      height:Math.min(requestedHeight??sourceHeight,maxH)};
  }
  const widthScale=maxW/sourceWidth, heightScale=maxH/sourceHeight;
  let desired;
  if(requestedWidth==null&&requestedHeight==null)desired=1;
  else desired=Math.min(requestedWidth==null?Infinity:requestedWidth/sourceWidth,
    requestedHeight==null?Infinity:requestedHeight/sourceHeight);
  const scale=Math.min(desired,widthScale,heightScale);
  const width=Math.min(maxW,sourceWidth*scale), height=Math.min(maxH,sourceHeight*scale);
  return positive(width)&&positive(height)?{width,height}:null;
}
