package com.apkc.semantic;
public class Casos {
    int campo;
    static int[] nulo() { return null; }
    static Casos objetoNulo() { return null; }
    static int numero(int n) { return n; }
    public static int longitudNula() { try { return nulo().length; } catch (NullPointerException e) { return 1; } }
    public static int lecturaNula() { try { return nulo()[0]; } catch (NullPointerException e) { return 2; } }
    public static int escrituraNula() { try { nulo()[0] = 4; return -1; } catch (NullPointerException e) { return 3; } }
    public static int lecturaLimite() { try { int[] a=new int[1]; return a[numero(1)]; } catch (IndexOutOfBoundsException e) { return 4; } }
    public static int escrituraLimite() { int[] a = new int[1]; try { a[numero(-1)] = 4; return -1; } catch (ArrayIndexOutOfBoundsException e) { return a[0] + 5; } }
    public static int longitudNegativa() { try { return new int[numero(-1)].length; } catch (NegativeArraySizeException e) { return 6; } }
    public static int monitorNulo() { try { synchronized (objetoNulo()) { return -1; } } catch (NullPointerException e) { return 7; } }
    public static int lanzarNulo() { try { throw (RuntimeException)null; } catch (NullPointerException e) { return 8; } }
    public static int leerCampoNulo() { try { return objetoNulo().campo; } catch (NullPointerException e) { return 9; } }
    public static int escribirCampoNulo() { try { objetoNulo().campo = 1; return -1; } catch (NullPointerException e) { return 10; } }
    public static int valido() { int[] a=new int[2]; a[1]=11; synchronized(a) { return a[1]+a.length-2; } }
}
