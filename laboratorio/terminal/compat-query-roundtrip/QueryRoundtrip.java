import java.io.EOFException;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;

public final class QueryRoundtrip {
    private static final String ESC = "\033", ST = ESC + "\\";
    private static void stty(String... args) throws Exception {
        String[] command = new String[args.length+2];
        command[0]="/bin/busybox";
        command[1]="stty";
        System.arraycopy(args,0,command,2,args.length);
        if(new ProcessBuilder(command).inheritIO().start().waitFor()!=0)
            throw new IllegalStateException("guest stty failed");
    }
    private static void terminalExchange(String request,String expected) throws Exception {
        System.out.print(request);
        System.out.flush();
        byte[] want=expected.getBytes(StandardCharsets.US_ASCII);
        byte[] reply=System.in.readNBytes(want.length);
        if(reply.length!=want.length)throw new EOFException("terminal reply ended");
        if(!Arrays.equals(reply,want))
            throw new IllegalStateException("terminal reply mismatch "+Arrays.toString(reply));
    }
    public static void main(String[] args) throws Exception {
        if(System.console()==null)throw new IllegalStateException("PTY unavailable");
        stty("-icanon","-echo","min","1","time","0");
        try {
            terminalExchange(ESC+"[1;38:5:196;48:2:16:32:64m"+ESC+"P$qm"+ST,
                ESC+"P1$r0;1;38:5:196;48:2:16:32:64m"+ST);
            terminalExchange(ESC+"]11;?"+ST,ESC+"]11;rgb:1010/1515/1d1d"+ST);
            terminalExchange(ESC+"P$qs"+ST,ESC+"P0$r"+ST);
            System.out.println(ESC+"[0m\r\nPTY-CONSULTAS-EXACTAS:SGR,RGB,NO-SOPORTADA");
        } finally {
            stty("icanon","echo");
        }
    }
}
