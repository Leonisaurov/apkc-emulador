public final class TerminalAcs {
 public static void main(String[] args) throws Exception {
  String e="\033";
  System.out.print(e+"[?1049h"+e+"[2J"+e+"[1;1H"+e+"(0lqqqk"+e+"(B"
    +e+"[2;1H"+e+")0\016x\017abc\016x\017"
    +e+"[3;1H\016mqqqj\017"+e+"[4;1HASCII:lqqqk"
    +e+"]52;c;DO-NOT-RENDER\007"+e+"PIGNORE-ALSO"+e+"\\"
    +e+"[5;1HACS-READY");
  System.out.flush();
  java.io.BufferedReader input = new java.io.BufferedReader(new java.io.InputStreamReader(System.in));
  if (!"q".equals(input.readLine())) System.exit(4);
  System.out.print(e+"[6;1HACS-FIN");
  System.out.flush();
 }
}
