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
    private static byte[] replyInt(int offset,int value){
        return packet(32).put(0,(byte)1).putInt(offset,value).array();
    }
    private static byte[] treeReply(int count){
        return packet(32).put(0,(byte)1).putInt(4,count).putShort(16,(short)count).array();
    }
    private static byte[] focusAttributes(boolean override,int state,int klass){
        return packet(44).put(0,(byte)1).putInt(4,3).putShort(12,(short)klass)
                .put(26,(byte)state).put(27,(byte)(override?1:0)).array();
    }
    private static byte[] focusGeometry(int x,int y,int w,int h){
        return packet(32).put(0,(byte)1).putShort(12,(short)x).putShort(14,(short)y)
                .putShort(16,(short)w).putShort(18,(short)h).array();
    }
    private static byte[] focusSetup(){
        var out=packet(92);
        out.put(0,(byte)1).putShort(6,(short)21);
        out.putInt(8+4,0x0a000000).putInt(8+8,0x000fffff).putShort(8+16,(short)3).put(8+20,(byte)1).put(8+21,(byte)1)
           .putInt(8+44,30).putShort(8+44+20,(short)640).putShort(8+44+22,(short)480);
        return out.array();
    }
    private static void focus(String label,int expectFocus,List<Integer> expected,byte[]...replies)throws Exception{
        var stream=new ByteArrayOutputStream();
        stream.writeBytes(focusSetup());
        for(byte[] r:replies)stream.writeBytes(r);
        var peer=new Witness(stream.toByteArray());
        try(var probe=X11VisibleWindow.handshake(peer,"MIT-MAGIC-COOKIE-1".getBytes(StandardCharsets.US_ASCII),new byte[16],640,480)){
            check(probe.prepareExplicitKey()==expectFocus,"wrong focus decision: "+label);
        }
        var out=ByteBuffer.wrap(peer.commands.toByteArray()).order(ByteOrder.LITTLE_ENDIAN);
        out.position(48);
        var actual=new java.util.ArrayList<Integer>();
        while(out.hasRemaining()){
            int begin=out.position(), op=Byte.toUnsignedInt(out.get());
            actual.add(op);
            int data=Byte.toUnsignedInt(out.get());
            int words=Short.toUnsignedInt(out.getShort());
            check(op!=42,"WM_TAKE_FOCUS must never force SetInputFocus");
            if(op==25){
                check(data==0&&words==11&&out.getInt()==100&&out.getInt()==0,"bad SendEvent recipient/propagation");
                check(out.get()==33&&out.get()==32&&out.getShort()==0&&out.getInt()==100&&out.getInt()==601,
                    "bad ICCCM ClientMessage envelope");
                check(out.getInt()==602&&out.getInt()==0x12345678&&out.getInt()==0&&out.getInt()==0&&out.getInt()==0,
                    "incorrect server timestamp or ClientMessage payload");
            }
            if(op==16)check(data==1,"must not create atoms");
            out.position(begin+words*4);
        }
        check(actual.equals(expected),label+": "+actual+" expected "+expected);
    }
    private static void focusCases()throws Exception{
        var none=replyInt(8,0);var pointerRoot=replyInt(8,1);
        var ours=replyInt(8,201);var other=replyInt(8,300);
        var ids=packet(4).putInt(100).array();
        var ids2=packet(8).putInt(100).putInt(200).array();
        var candidate=focusAttributes(false,2,1);
        var geometry=focusGeometry(0,0,320,200);
        var protocols=replyInt(8,601);var takeFocus=replyInt(8,602);
        var advertised=packet(36).put(0,(byte)1).put(1,(byte)32).putInt(4,1)
                 .putInt(8,4).putInt(16,1).putInt(32,602).array();
        var unknownProtocol=packet(36).put(0,(byte)1).put(1,(byte)32).putInt(4,1)
                 .putInt(8,4).putInt(16,1).putInt(32,603).array();
        var stamp=packet(32).put(0,(byte)28).putInt(4,0x0a000001).putInt(8,31).putInt(12,0x12345678).array();
        var noTime=packet(32).put(0,(byte)28).putInt(4,0x0a000001).putInt(8,31).array();
        var parent=packet(32).put(0,(byte)1).putInt(8,30).putInt(12,100).array();
        var otherParent=packet(32).put(0,(byte)1).putInt(8,30).putInt(12,30).array();
        int REFUSED=X11VisibleWindow.FOCUS_REFUSED, ALREADY=X11VisibleWindow.FOCUS_ALREADY_OWNED,
            ACCEPTED=X11VisibleWindow.FOCUS_ACCEPTED;
        var sequence=List.of(43,36,43,15,3,14,20,16,16,16,20,1,18,25,37,43,15);
        focus("None with proxy",ACCEPTED,sequence,none,none,treeReply(1),ids,candidate,geometry,none,none,
              protocols,takeFocus,advertised,stamp,ours,parent);
        focus("PointerRoot with proxy",ACCEPTED,sequence,pointerRoot,pointerRoot,treeReply(1),ids,candidate,geometry,none,none,
              protocols,takeFocus,advertised,stamp,ours,parent);
        focus("post-offer unrelated focus",REFUSED,sequence,none,none,treeReply(1),ids,candidate,geometry,none,none,
              protocols,takeFocus,advertised,stamp,other,otherParent);
        byte[] foreignEvent=packet(32).put(0,(byte)28).putInt(4,300).putInt(8,31).put(16,(byte)1).array();
        var unexpectedStream=new ByteArrayOutputStream();
        for(byte[] packet:List.of(focusSetup(),none,none,treeReply(1),ids,candidate,geometry,none,none,
                                  protocols,takeFocus,advertised,stamp,foreignEvent,ours,parent))
            unexpectedStream.writeBytes(packet);
        var interleaved=new Witness(unexpectedStream.toByteArray());
        try(var probe=X11VisibleWindow.handshake(interleaved,"MIT-MAGIC-COOKIE-1".getBytes(StandardCharsets.US_ASCII),new byte[16],640,480)){
            try{probe.prepareExplicitKey();throw new AssertionError("unexpected event must not masquerade as a reply");}
            catch(IOException expected){check(expected.getMessage().equals("bad fixed X11 reply"),"wrong interleaved rejection");}
        }
        check(!interleaved.isOpen(),"abort must close helper connection");
        focus("bad timestamp",REFUSED,List.of(43,36,43,15,3,14,20,16,16,16,20,1,18,37),
              none,none,treeReply(1),ids,candidate,geometry,none,none,protocols,takeFocus,advertised,noTime);
        focus("not opted into WM protocol",REFUSED,List.of(43,36,43,15,3,14,20,16,16,16,20,37),
              none,none,treeReply(1),ids,candidate,geometry,none,none,protocols,takeFocus,unknownProtocol);
        focus("existing-focus",ALREADY,List.of(43),other);
        focus("race-another-client",REFUSED,List.of(43,36,43,37),none,other);
        focus("too-many",REFUSED,List.of(43,36,43,15,37),none,none,treeReply(17));
        focus("none-mapped",REFUSED,List.of(43,36,43,15,37),none,none,treeReply(0));
        focus("tiny-only",REFUSED,List.of(43,36,43,15,3,14,37),none,none,treeReply(1),ids,candidate,focusGeometry(0,0,1,1));
        focus("override-only",REFUSED,List.of(43,36,43,15,3,14,37),none,none,treeReply(1),ids,focusAttributes(true,2,1),geometry);
        focus("offscreen-only",REFUSED,List.of(43,36,43,15,3,14,37),none,none,treeReply(1),ids,candidate,focusGeometry(640,0,320,200));
        focus("two-visible-including-popup",REFUSED,List.of(43,36,43,15,3,14,3,14,37),
              none,none,treeReply(2),ids2,candidate,geometry,focusAttributes(true,2,1),geometry);
        focus("tiny-helper",ACCEPTED,List.of(43,36,43,15,3,14,3,14,20,16,16,16,20,1,18,25,37,43,15),
              none,none,treeReply(2),ids2,candidate,geometry,candidate,focusGeometry(0,0,1,1),none,none,
              protocols,takeFocus,advertised,stamp,ours,parent);
        focus("single-ICCCM-dialog",REFUSED,List.of(43,36,43,15,3,14,20,37),
              none,none,treeReply(1),ids,candidate,geometry,replyInt(8,33));
        byte[] knownType=replyInt(8,521), normal=replyInt(8,522);
        byte[] propertyType=packet(36).put(0,(byte)1).put(1,(byte)32).putInt(4,1)
                .putInt(8,4).putInt(16,1).putInt(32,522).array();
        focus("EWMH-normal",ACCEPTED,List.of(43,36,43,15,3,14,20,16,20,16,16,16,20,1,18,25,37,43,15),
              none,none,treeReply(1),ids,candidate,geometry,none,knownType,propertyType,normal,
              protocols,takeFocus,advertised,stamp,ours,parent);
        focus("EWMH-other-type",REFUSED,List.of(43,36,43,15,3,14,20,16,20,16,37),
              none,none,treeReply(1),ids,candidate,geometry,none,knownType,propertyType,replyInt(8,523));
        check(SwingGuestSerialDisplay.explicitFocusCode("F N up")==java.awt.event.KeyEvent.VK_UP,"explicit arrow");
        check(SwingGuestSerialDisplay.explicitFocusCode("F E")==java.awt.event.KeyEvent.VK_ENTER,"explicit enter");
        for(String unsafe:List.of("F","F T abc","F N alt","F  E","F N up extra")){
            try{SwingGuestSerialDisplay.explicitFocusCode(unsafe);throw new AssertionError("bad key accepted: "+unsafe);}
            catch(IllegalArgumentException expected){}
        }
        System.out.println("APKC_X11_ICCCM_FOCUS_SERVER_TIMESTAMP_PROXY_AND_ATOMIC_NEGATIVES_OK");
    }

    public static void main(String[] args)throws Exception{
        focusCases();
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
