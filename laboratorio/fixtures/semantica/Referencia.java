import com.apkc.semantic.Casos;
public class Referencia {
 public static void main(String[] args) throws Exception {
   String[] nombres={"longitudNula","lecturaNula","escrituraNula","lecturaLimite","escrituraLimite","longitudNegativa","monitorNulo","lanzarNulo","leerCampoNulo","escribirCampoNulo","valido"};
   for(int i=0;i<nombres.length;i++){int n=(Integer)Casos.class.getMethod(nombres[i]).invoke(null);if(n!=i+1)throw new AssertionError(nombres[i]+": "+n);System.out.println(nombres[i]+"="+n);}
 }
}
