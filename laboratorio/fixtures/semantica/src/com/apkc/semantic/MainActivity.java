package com.apkc.semantic;
import android.app.Activity;
import android.os.Bundle;
import android.view.View;
import android.widget.TextView;
public class MainActivity extends Activity {
 @Override public void onCreate(Bundle state){super.onCreate(state);setContentView(R.layout.main);final TextView r=(TextView)findViewById(R.id.resultado);findViewById(R.id.probar).setOnClickListener(new View.OnClickListener(){public void onClick(View v){
   int[] resultados={Casos.longitudNula(),Casos.lecturaNula(),Casos.escrituraNula(),Casos.lecturaLimite(),Casos.escrituraLimite(),Casos.longitudNegativa(),Casos.monitorNulo(),Casos.lanzarNulo(),Casos.leerCampoNulo(),Casos.escribirCampoNulo(),Casos.valido()};
   int aciertos=0;for(int i=0;i<resultados.length;i++){if(resultados[i]==i+1)aciertos++;}r.setText("Casos correctos: "+aciertos+" / "+resultados.length);
 }});}
}
