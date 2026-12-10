package com.apkc.nav;
import android.app.Activity;
import android.app.AlertDialog;
import android.content.DialogInterface;
import android.content.Intent;
import android.os.Bundle;
import android.view.View;
import android.widget.TextView;
public class MainActivity extends Activity {
  private int n=0;
  TextView counter,result,lifecycle;
  @Override public void onCreate(Bundle state){super.onCreate(state);setContentView(R.layout.main);
    counter=(TextView)findViewById(R.id.contador);result=(TextView)findViewById(R.id.resultado);lifecycle=(TextView)findViewById(R.id.ciclo);
    findViewById(R.id.sumar).setOnClickListener(new View.OnClickListener(){public void onClick(View v){n++;counter.setText(String.valueOf(n));}});
    findViewById(R.id.abrir).setOnClickListener(new View.OnClickListener(){public void onClick(View v){Intent i=new Intent(MainActivity.this,DetailsActivity.class);i.putExtra("dato",String.valueOf(n));startActivity(i);}});
    findViewById(R.id.dialogo).setOnClickListener(new View.OnClickListener(){public void onClick(View v){new AlertDialog.Builder(MainActivity.this).setTitle("Confirmación").setMessage("¿Guardar cambio?").setPositiveButton("Aceptar",new DialogInterface.OnClickListener(){public void onClick(DialogInterface d,int which){result.setText("Aceptado");}}).setNegativeButton("Cancelar",new DialogInterface.OnClickListener(){public void onClick(DialogInterface d,int which){result.setText("Cancelado");}}).show();}});
  }
  @Override protected void onRestart(){super.onRestart();lifecycle.setText("Actividad reanudada");}
}
