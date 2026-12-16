/* Regular glibc startup, using Debian i386's existing dynamic loader. */
.text
.globl _start
.type _start,@function
_start:
    xorl %ebp,%ebp
    popl %esi
    movl %esp,%ecx
    andl $-16,%esp
    pushl %eax
    pushl %esp
    pushl %edx
    pushl $0
    pushl $0
    pushl %ecx
    pushl %esi
    pushl $apkc_main
    call __libc_start_main@PLT
    hlt
.size _start, .-_start
.section .note.GNU-stack,"",@progbits
