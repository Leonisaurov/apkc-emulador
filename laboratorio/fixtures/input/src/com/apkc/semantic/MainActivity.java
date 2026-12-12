package com.apkc.semantic;
import android.app.Activity;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.hardware.input.InputManager;
import android.view.InputDevice;
import android.view.View;
import android.widget.TextView;
public class MainActivity extends Activity implements InputManager.InputDeviceListener {
 InputManager input; TextView output; int added,changed,removed; String last="NONE"; boolean same;
 public void onCreate(Bundle b){super.onCreate(b);setContentView(R.layout.main);output=(TextView)findViewById(R.id.resultado);input=(InputManager)getSystemService(INPUT_SERVICE);same=input==getSystemService(InputManager.class);input.registerInputDeviceListener(this,new Handler(Looper.getMainLooper()));input.registerInputDeviceListener(this,null);findViewById(R.id.stop).setOnClickListener(new View.OnClickListener(){public void onClick(View v){input.unregisterInputDeviceListener(MainActivity.this);last="UNREGISTERED";show();}});findViewById(R.id.query).setOnClickListener(new View.OnClickListener(){public void onClick(View v){show();}});show();}
 public void onInputDeviceAdded(int id){added++;last="ADD "+id;show();}
 public void onInputDeviceChanged(int id){changed++;last="CHANGE "+id;show();}
 public void onInputDeviceRemoved(int id){removed++;last="REMOVE "+id;show();}
 void show(){String s="SAME="+same+"\nADD="+added+" CHANGE="+changed+" REMOVE="+removed+"\nLAST="+last;int[] ids=input.getInputDeviceIds();s+="\nCOUNT="+ids.length;for(int id:ids){InputDevice d=input.getInputDevice(id);s+="\nID="+id+" SOURCE="+d.getSources()+"\n"+d.getName()+"\nVIRTUAL="+d.isVirtual()+" KEY="+d.getKeyboardType();}s+="\nSTATIC="+InputDevice.getDeviceIds().length;output.setText(s);}
}
