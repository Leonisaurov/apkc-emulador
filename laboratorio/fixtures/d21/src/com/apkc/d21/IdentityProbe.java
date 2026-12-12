package com.apkc.d21;
import java.util.*;
public final class IdentityProbe {
 private static void require(boolean b){if(!b)throw new AssertionError("identity invariant");}
 public static void verify(){
  IdentityHashMap<Object,Boolean> m=new IdentityHashMap<>(); Set<Object> s=Collections.newSetFromMap(m);
  Object a=new Object(), b=new Object(), c=new Object();
  require(s.add(a)&&!s.add(a)&&s.add(b)&&s.add(null)&&!s.add(null));
  require(s.size()==3&&m.size()==3&&m.get(a)==Boolean.TRUE&&m.get(b)==Boolean.TRUE&&!s.contains(c));
  Set<Object> wrapped=Collections.synchronizedSet(s);require(wrapped!=s&&wrapped.remove(b)&&!m.containsKey(b));
  Iterator<Object> it=s.iterator();Object first=it.next();it.remove();require(!m.containsKey(first)&&s.size()==1);
  try{it.remove();throw new AssertionError("double remove accepted");}catch(IllegalStateException expected){}
  Iterator<Object> changed=s.iterator();s.add(c);
  try{changed.next();throw new AssertionError("modification accepted");}catch(ConcurrentModificationException expected){}
  try{Collections.newSetFromMap(m);throw new AssertionError("nonempty map accepted");}catch(IllegalArgumentException expected){}
  m.keySet().clear();require(s.isEmpty()&&m.isEmpty());
  System.out.println("IDENTITY=PASS");
 }
 public static void main(String[] args){verify();}
}
