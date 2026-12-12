/* Authored Linux i386 fixture. Uses the guest's existing Xlib, not a mock/display server.
 * Minimal Xlib ABI declarations keep additional development packages out of the guest.
 * No application file input, shell calls, network endpoint, or injected X events. */
typedef struct _XDisplay Display;
typedef unsigned long Window;
typedef struct _XGC *GC;
typedef struct {
    int type; unsigned long serial; int send_event; Display *display; Window window;
    Window root, subwindow; unsigned long time;
    int x, y, x_root, y_root; unsigned int state, keycode; int same_screen;
} XKeyEvent;
typedef union { int type; XKeyEvent key; long pad[24]; } XEvent;
typedef struct { int x, y; } Ratio;
typedef struct {
    long flags;
    int x,y,width,height,min_width,min_height,max_width,max_height,width_inc,height_inc;
    Ratio min_aspect,max_aspect;
    int base_width,base_height,win_gravity;
} XSizeHints;
extern Display *XOpenDisplay(const char *);
extern Window XDefaultRootWindow(Display *);
extern Window XCreateSimpleWindow(Display *, Window,int,int,unsigned,unsigned,unsigned,unsigned long,unsigned long);
extern int XStoreName(Display *,Window,const char *);
extern int XSelectInput(Display *,Window,long);
extern void XSetWMNormalHints(Display *,Window,XSizeHints *);
extern int XGetTransientForHint(Display *,Window,Window *);
extern int XSetTransientForHint(Display *,Window,Window);
extern int XMapWindow(Display *,Window);
extern int XDestroyWindow(Display *,Window);
extern int XSetWindowBackground(Display *,Window,unsigned long);
extern int XClearWindow(Display *,Window);
extern int XFlush(Display *);
extern int XNextEvent(Display *,XEvent *);
extern unsigned long XLookupKeysym(XKeyEvent *,int);
extern int puts(const char *);
extern int fflush(void *);

static void receipt(const char *name) { puts(name); fflush(0); }
static Window make(Display *d, Window root, const char *name, int x,int y,int width,int height,
                   unsigned long color, Window parent) {
    Window w = XCreateSimpleWindow(d,root,x,y,width,height,0,0,color);
    XStoreName(d,w,name);
    XSelectInput(d,w,1L); /* KeyPressMask */
    XSizeHints hints = {.flags=3, .x=x,.y=y,.width=width,.height=height}; /* USPosition | USSize */
    XSetWMNormalHints(d,w,&hints);
    if(parent) XSetTransientForHint(d,w,parent);
    XMapWindow(d,w);
    XFlush(d);
    return w;
}
static void paint(Display *d,Window w,unsigned long rgb) {
    XSetWindowBackground(d,w,rgb);
    XClearWindow(d,w);
    XFlush(d);
}
int apkc_main(void) {
    Display *d=XOpenDisplay(0);
    if(!d) return 5;
    Window root=XDefaultRootWindow(d);
    Window main=make(d,root,"APKC Native Main",30,48,232,150,0x244ec4,0), dialog=0;
    receipt("X11_NATIVE_MAIN_CREATED");
    for(;;) {
        XEvent ev;
        XNextEvent(d,&ev);
        if(ev.type!=2 || ev.key.send_event) continue; /* genuine X server KeyPress */
        unsigned long key=XLookupKeysym(&ev.key,0);
        if(ev.key.window==main && key=='a') {
            paint(d,main,0x832ec7); receipt("X11_NATIVE_MAIN_KEY_A");
        } else if(ev.key.window==main && key==0xff0d && !dialog) {
            dialog=make(d,root,"APKC Native Dialog",330,165,218,140,0xc34b21,main);
            Window actual = 0;
            if(!XGetTransientForHint(d,dialog,&actual) || actual!=main) return 6;
            receipt("X11_NATIVE_TRANSIENT_REAL_PARENT");
        } else if(dialog && ev.key.window==dialog && key=='b') {
            paint(d,dialog,0x287eae); receipt("X11_NATIVE_DIALOG_KEY_B");
        } else if(ev.key.window==main && key=='c') {
            paint(d,main,0x36a145); receipt("X11_NATIVE_MAIN_KEY_C");
        } else if(dialog && ev.key.window==dialog && key==0xff0d) {
            XDestroyWindow(d,dialog); XFlush(d); dialog=0; receipt("X11_NATIVE_DIALOG_CLOSED");
        } else {
            receipt(ev.key.window==main ? "X11_NATIVE_UNEXPECTED_MAIN_KEY" : "X11_NATIVE_UNEXPECTED_DIALOG_KEY");
        }
    }
}
