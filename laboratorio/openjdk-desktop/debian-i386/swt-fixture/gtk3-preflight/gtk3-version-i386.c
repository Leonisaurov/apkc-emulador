/* Authored freestanding ELF-i386 GTK3 test. Run only in the disposable
 * namespace/sysroot with verified packages, not in the Chromium VM. */
extern unsigned int gtk_get_major_version(void);
extern unsigned int gtk_get_minor_version(void);
extern unsigned int gtk_get_micro_version(void);
extern unsigned long gtk_entry_get_type(void);
extern unsigned long gtk_button_get_type(void);

static void say(const char *s, unsigned int n) {
    __asm__ volatile("int $0x80" : : "a"(4), "b"(1), "c"(s), "d"(n) : "memory");
}
static void number(unsigned int v) {
    char buf[12];
    unsigned int i=sizeof(buf);
    do { buf[--i] = (char)('0' + v%10); v/=10; } while (v);
    say(buf+i,sizeof(buf)-i);
}
__attribute__((noreturn)) void _start(void) {
    const unsigned int major=gtk_get_major_version();
    const unsigned int minor=gtk_get_minor_version();
    const unsigned int micro=gtk_get_micro_version();
    const unsigned long entry=gtk_entry_get_type(), button=gtk_button_get_type();
    say("APKC_GTK_NATIVE_VERSION ",24);
    number(major); say(".",1); number(minor); say(".",1); number(micro); say("\n",1);
    if (entry && button && entry!=button) say("APKC_GTK_DISTINCT_ENTRY_BUTTON_TYPES_OK\n",40);
    __asm__ volatile("int $0x80" : : "a"(1), "b"((major==3 && entry && button && entry!=button)?0:1) : "memory");
    __builtin_unreachable();
}
