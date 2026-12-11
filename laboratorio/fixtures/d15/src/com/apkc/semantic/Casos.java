package com.apkc.semantic;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
public class Casos {
    private static boolean frames() {
        StackTraceElement[] a=Thread.currentThread().getStackTrace();
        boolean inner=false;
        for (int i=0;i<a.length;i++) {
            if (a[i].getClassName().equals("com.apkc.semantic.Casos") && a[i].getMethodName().equals("frames") && a[i].getLineNumber()>0) inner=true;
            if(inner && a[i].getClassName().equals("com.apkc.semantic.Casos") && a[i].getMethodName().equals("run")) return true;
        }
        return false;
    }
    private static RuntimeException created() {return new IllegalStateException("original");}
    private static void rethrow(RuntimeException e) {throw e;}
    private static boolean exceptionFrames() {
        RuntimeException ex=created();
        try {rethrow(ex);} catch(RuntimeException e) {
            StackTraceElement[] a=e.getStackTrace();
            if(a.length<2 || !a[0].getMethodName().equals("created") || !a[1].getMethodName().equals("exceptionFrames") || a[0].getLineNumber()<=0 || !e.getMessage().equals("original")) return false;
            a[0]=null;
            if(e.getStackTrace()[0]==null) return false;
            StackTraceElement[] empty=new StackTraceElement[0];
            e.setStackTrace(empty);
            return e.getStackTrace().length==0;
        }
        return false;
    }
    private static boolean reader() throws IOException {
        byte[] bytes={(byte)0xC3,(byte)0xB1,13,10,65,13,66,10};
        BufferedReader r=new BufferedReader(new InputStreamReader(new ByteArrayInputStream(bytes),StandardCharsets.UTF_8));
        return "ñ".equals(r.readLine()) && "A".equals(r.readLine()) && "B".equals(r.readLine()) && r.readLine()==null && "UTF-8".equals(StandardCharsets.UTF_8.name());
    }
    private static boolean set() {
        Set<String> s=Collections.emptySet();
        if(!s.isEmpty() || s.size()!=0 || s.iterator().hasNext() || s.contains("x")) return false;
        try{s.add("x");return false;}catch(UnsupportedOperationException expected){}
        return s.isEmpty();
    }
    private static boolean replaceChars() {
        String s="a.b.ñ😀";
        return "a/b/ñ😀".equals(s.replace('.', '/')) && s==s.replace('q','x') && s==s.replace('a','a') && "a.b.é😀".equals(s.replace('ñ','é'));
    }
    private static boolean sourceFile() {
        StackTraceElement f=created().getStackTrace()[0];
        return "Casos.java".equals(f.getFileName()) && f.getLineNumber()>0 && !f.isNativeMethod();
    }
    private static boolean primitiveClasses() {
        Class<?>[] primitives={Boolean.TYPE,Byte.TYPE,Character.TYPE,Short.TYPE,Integer.TYPE,Long.TYPE,Float.TYPE,Double.TYPE,Void.TYPE};
        String[] names={"boolean","byte","char","short","int","long","float","double","void"};
        for(int i=0;i<primitives.length;i++) {
            Class<?> c=primitives[i];
            if(c==null || !c.isPrimitive() || c.isArray() || c.getComponentType()!=null || !names[i].equals(c.getName()) || !names[i].equals(c.getSimpleName()) || !names[i].equals(c.getCanonicalName()))return false;
        }
        return Integer.TYPE==int.class && Boolean.TYPE==boolean.class && Void.TYPE==void.class && Integer.TYPE!=Integer.class && !Integer.class.isPrimitive() && int[][].class.isArray() && !int[][].class.isPrimitive() && int[][].class.getComponentType()==int[].class && int[].class.getComponentType()==Integer.TYPE && "[[I".equals(int[][].class.getName()) && "int[][]".equals(int[][].class.getCanonicalName()) && "[Ljava.lang.String;".equals(String[].class.getName());
    }
    public static String run() {
        String a=set()?"SET=PASS":"SET=FAIL";
        String b=frames()?"THREAD=PASS":"THREAD=FAIL";
        String c=exceptionFrames()?"THROWABLE=PASS":"THROWABLE=FAIL";
        String d;try{d=reader()?"UTF8=PASS":"UTF8=FAIL";}catch(IOException e){d="UTF8=FAIL";}
        return a+"\n"+b+"\n"+c+"\n"+d+"\n"+(replaceChars()?"REPLACE=PASS":"REPLACE=FAIL")+"\n"+(sourceFile()?"SOURCE=PASS":"SOURCE=FAIL")+"\n"+(primitiveClasses()?"CLASS=PASS":"CLASS=FAIL");
    }
    public static void main(String[] args){System.out.println(run());}
}
