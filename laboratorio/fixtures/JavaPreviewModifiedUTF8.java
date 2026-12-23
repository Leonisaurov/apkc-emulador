public final class JavaPreviewModifiedUTF8 {
    public static void main(String[] args) {
        System.out.println("ASCII");
        System.out.println("NUL:\000:end");
        System.out.println("BMP:é 日本語 \u007f\u0080\u07ff\u0800\uffff");
        System.out.println("Supplementary:\uD800\uDC00 🙂 \uDBFF\uDFFF");
        System.out.println("🙂".equals("\uD83D\uDE42") ? 1 : 0);
        System.out.println("é".equals("e\u0301") ? 1 : 0);
    }
}
