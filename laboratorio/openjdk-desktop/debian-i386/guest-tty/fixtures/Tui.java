import java.nio.charset.StandardCharsets;
public final class Tui {
    private static ProcessBuilder stty(String... params) {
        String path = new java.io.File("/bin/busybox").isFile() ? "/bin/busybox" : "/bin/stty";
        var list = new java.util.ArrayList<String>();
        list.add(path);
        if (path.endsWith("busybox")) list.add("stty");
        java.util.Collections.addAll(list,params);
        return new ProcessBuilder(list).redirectInput(ProcessBuilder.Redirect.INHERIT);
    }
    public static void main(String... args) throws Exception {
        if (System.console() == null) System.exit(10);
        var raw = stty("-icanon","-echo","min","1","time","0").redirectErrorStream(true).start();
        if (raw.waitFor() != 0) System.exit(11);
        try {
            screen("APKC-TUI:0");
            for(int key;(key=System.in.read())!=-1;){
                if(key=='q') break;
                if(key=='r') {
                    var s=stty("size").start();
                    String geom = new String(s.getInputStream().readAllBytes(), StandardCharsets.UTF_8).trim();
                    if(s.waitFor()!=0) System.exit(13);
                    screen("APKC-SIZE:"+geom);
                }
                if(key==27 && System.in.read()=='[' && System.in.read()=='A') screen("APKC-TUI:1");
            }
        } finally {
            stty("icanon","echo").start().waitFor();
        }
        System.out.println("APKC-TUI-FIN");
    }
    private static void screen(String value) {
        System.out.print("\u001b[2J\u001b[H"+value+"\u001b[2;3H");
        System.out.flush();
    }
}
