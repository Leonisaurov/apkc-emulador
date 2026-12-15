import java.io.InputStream;
import java.security.MessageDigest;
import java.util.HexFormat;

public final class LargeResource {
    private static final int SIZE = 1_572_864;
    public static void main(String[] args) throws Exception {
        if (System.console()==null) throw new IllegalStateException("No controlling terminal");
        MessageDigest digest=MessageDigest.getInstance("SHA-256");
        int total=0;
        try(InputStream in=LargeResource.class.getResourceAsStream("/intake-data.bin")){
            if(in==null)throw new IllegalStateException("resource missing");
            byte[] bytes=new byte[4096];
            int n;
            while((n=in.read(bytes))!=-1){
                for(int i=0;i<n;i++)
                    if(bytes[i]!=(byte)((total+i)&255))throw new IllegalStateException("resource byte mismatch");
                total+=n;
                if(total>SIZE)throw new IllegalStateException("resource limit");
                digest.update(bytes,0,n);
            }
        }
        String sha=HexFormat.of().formatHex(digest.digest());
        if(total!=SIZE)throw new IllegalStateException("resource size mismatch");
        System.out.println("APKC-V2-RECURSO:"+total+":"+sha);
    }
}
