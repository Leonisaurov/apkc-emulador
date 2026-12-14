import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.channels.ByteChannel;
import java.nio.charset.StandardCharsets;
import java.util.List;

/** Synthetic exact X11 replies through the production private-socket protocol parser. */
public final class X11VisibleWindowHarness {
    private record Child(int x,int y,int width,int height,int state,int klass) {
        Child(int x,int y,int width,int height){this(x,y,width,height,2,1);}
    }
    private static void check(boolean ok,String why) { if(!ok) throw new AssertionError(why); }
    private static ByteBuffer packet(int bytes){return ByteBuffer.allocate(bytes).order(ByteOrder.LITTLE_ENDIAN);}
    private static void expect(ByteBuffer write,int op,int id){
        check(write.remaining()>=8&&write.get()==op&&write.get()==0&&write.getShort()==2&&write.getInt()==id,
                "unexpected probe request");
    }

    private static final class Witness implements ByteChannel {
        private final ByteBuffer response;
        final ByteArrayOutputStream commands=new ByteArrayOutputStream();
        boolean opened=true;

        Witness(byte[] response){this.response=ByteBuffer.wrap(response);}
        public boolean isOpen(){return opened;}
        public void close(){opened=false;}
        public int read(ByteBuffer dst){
            if (!response.hasRemaining())return -1;
            int n=Math.min(7,Math.min(dst.remaining(),response.remaining()));
            for(int i=0;i<n;i++)dst.put(response.get());
            return n;
        }
        public int write(ByteBuffer src){
            int n=Math.min(5,src.remaining());
            for(int i=0;i<n;i++)commands.write(src.get());
            return n;
        }
    }

    private static boolean probe(int expectW,int expectH,int rootW,int rootH,
                                 int rootBytes,List<Child> children,String expectedError)throws Exception{
        int rootOffset=44,root=30;
        byte[] name="MIT-MAGIC-COOKIE-1".getBytes(StandardCharsets.US_ASCII);
        var replies=new ByteArrayOutputStream();
        replies.writeBytes(packet(8).put(0,(byte)1).putShort(6,(short)((rootOffset+rootBytes)/4)).array());
        var setup=packet(rootOffset+rootBytes).putShort(16,(short)3).put(20,(byte)1).put(21,(byte)1);
        setup.putInt(rootOffset,root);
        if(rootBytes>=24)setup.putShort(rootOffset+20,(short)rootW).putShort(rootOffset+22,(short)rootH);
        replies.writeBytes(setup.array());
        replies.writeBytes(packet(32).put(0,(byte)1).putInt(4,children.size()).putShort(16,(short)children.size()).array());
        var ids=packet(4*children.size());
        for(int i=0;i<children.size();i++)ids.putInt(4*i,100+i);
        replies.writeBytes(ids.array());
        for(var c:children){
            replies.writeBytes(packet(44).put(0,(byte)1).putInt(4,3).putShort(12,(short)c.klass).put(26,(byte)c.state).array());
            if(c.state==2&&c.klass==1)replies.writeBytes(packet(32).put(0,(byte)1)
                    .putShort(12,(short)c.x).putShort(14,(short)c.y)
                    .putShort(16,(short)c.width).putShort(18,(short)c.height).array());
        }
        var peer=new Witness(replies.toByteArray());
        try(var probe=X11VisibleWindow.handshake(peer,name,new byte[16],expectW,expectH)){
            check(expectedError==null,"profile check unexpectedly passed");
            boolean result=probe.hasMappedWindow(null);
            var commands=ByteBuffer.wrap(peer.commands.toByteArray()).order(ByteOrder.LITTLE_ENDIAN);
            check(commands.remaining()>=48&&commands.get(0)=='l',"bad X11 auth greeting");
            commands.position(48);
            expect(commands,15,root);
            for(int i=0;i<children.size()&&commands.hasRemaining();i++){
                var c=children.get(i);
                expect(commands,3,100+i);
                if(c.state==2&&c.klass==1)expect(commands,14,100+i);
            }
            check(!commands.hasRemaining(),"unexpected additional request");
            return result;
        }catch(IOException error){
            check(expectedError!=null&&error.getMessage().contains(expectedError),"wrong refusal: "+error);
            check(peer.commands.size()==48,"rejected geometry cannot query the root");
            return false;
        }
    }
    public static void main(String[] args)throws Exception{
        var beyond=new Child(760,540,220,120);
        check(probe(1024,768,1024,768,40,List.of(beyond),null),"wide-only real area failed");
        check(!probe(640,480,640,480,40,List.of(beyond),null),"wide location misdetected on 640");
        check(probe(640,480,640,480,40,List.of(new Child(50,80,250,120)),null),"legacy 640 window");
        check(probe(800,600,800,600,40,List.of(new Child(630,465,150,125)),null),"tall overlap");
        check(!probe(1024,768,1024,768,40,List.of(
                new Child(760,540,1,1),new Child(1024,767,10,10),new Child(10,768,10,10),
                new Child(-10,30,10,10),new Child(10,-10,10,10),
                new Child(760,540,50,50,0,1),new Child(760,540,50,50,2,2)),null),
                "tiny, offscreen, unmapped or InputOnly helper should not enable GUI");
        check(!probe(1024,768,1024,768,40,List.of(),null),"no window must be normal");
        check(probe(1024,768,1024,768,40,List.of(new Child(1023,767,2,2)),null),"last-pixel intersection");
        probe(1024,768,640,480,40,List.of(),"unexpected X11 screen dimensions");
        probe(1024,768,1024,768,24,List.of(),"truncated X11 screen");
        System.out.println("APKC_X11_WIDE_RIGHT_ONLY_EXACT_ROOT_LEGACY_NO_WINDOW_AND_HELPER_REJECTIONS_OK");
    }
}
