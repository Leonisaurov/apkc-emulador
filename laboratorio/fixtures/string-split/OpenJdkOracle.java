import java.util.Arrays;

public final class OpenJdkOracle {
    public static void main(String[] args) {
        System.out.println(Arrays.toString("abc".split("^")));
        System.out.println(Arrays.toString("abc".split("a")));
        System.out.println(Arrays.toString("a.b.".split("\\Q.\\E")));
        System.out.println(Arrays.toString("a.b.c".split("\\Q.\\E", 2)));
    }
}
