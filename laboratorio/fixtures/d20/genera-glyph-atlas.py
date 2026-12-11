import cv2,numpy as np,base64
atlas=np.zeros((12*80,16*80),np.uint8); widths=[]
for bold in range(2):
 w=[]
 for i in range(95):
  ch=chr(32+i); x=(i%16)*80;y=(i//16+bold*6)*80
  t=4 if bold else 2
  (a,h),_=cv2.getTextSize(ch,cv2.FONT_HERSHEY_DUPLEX,2,t);w.append(a)
  cv2.putText(atlas,ch,(x+2,y+56),cv2.FONT_HERSHEY_DUPLEX,2,255,t,cv2.LINE_AA)
 widths.append(w)
_,png=cv2.imencode('.png',atlas)
print(base64.b64encode(png).decode())
print(widths)
