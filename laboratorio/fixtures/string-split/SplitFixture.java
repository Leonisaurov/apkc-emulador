package com.apkc.stringsplit;

public final class SplitFixture {
    private SplitFixture() {}

    public static String[] zeroWidth() {
        return "abc".split("^");
    }

    public static String[] positiveWidth() {
        return "abc".split("a");
    }

    public static String[] quotedLiteral() {
        return "a.b.".split("\\Q.\\E");
    }

    public static String[] positiveLimit() {
        return "a.b.c".split("\\Q.\\E", 2);
    }
}
