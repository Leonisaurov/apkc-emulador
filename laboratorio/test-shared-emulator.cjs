const http = require('node:http'), fs = require('node:fs'), assert = require('node:assert/strict');
const {chromium} = require('playwright');
// Serve only the production module graph, not arbitrary files in the checkout.
// New canonical imports must be reflected here rather than silently mocked.
const archivosModulo = new Set(['/shared-emulator.mjs','/android-superficie.mjs','/android-session.mjs',
  '/campo-editable.js','/perfil-invitado.mjs','/locale-app.js','/marco-guardado.mjs',
  '/desplazamiento-guardado.mjs','/pantalla-marco.js']);
const cargados = new Set(), faltantes = [];
const server = http.createServer((req, res) => {
  if (req.url === '/') {
    res.setHeader('Content-Type', 'text/html');
    return res.end('<meta name="viewport" content="width=device-width"><div id="studio"><canvas></canvas></div><div id="standalone"><canvas></canvas></div>');
  }
  if (!archivosModulo.has(req.url)) {
    if (/\.m?js$/.test(req.url)) faltantes.push(req.url);
    return res.writeHead(404).end();
  }
  cargados.add(req.url);
  res.setHeader('Content-Type', 'text/javascript');
  res.end(fs.readFileSync(__dirname + req.url));
});
(async () => {
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  let browser;
  try {
    browser = await chromium.launch({executablePath: process.env.CHROME || undefined});
    for (const mobile of [false, true]) {
      cargados.clear(); faltantes.length=0;
      const page = await browser.newPage({isMobile: mobile, hasTouch: mobile});
      await page.goto('http://127.0.0.1:' + server.address().port);
      await page.evaluate(async () => {
        const {mountEmulatorControls} = await import('/shared-emulator.mjs');
        const calls = window.calls = [];
        window.testHosts = {};
        for (const name of ['studio', 'standalone']) {
          const root = document.getElementById(name), canvas = root.querySelector('canvas');
          canvas.dataset.session = name;
          const listeners = new Set();
          const state = {enabled: {back: false, openLast: true, buildRun: true, restart: true}};
          const storage = Object.freeze({key: name}), registry = Object.freeze({name});
          const actions = {back() { calls.push([name, 'back']); },
            openLast(ctx) {
              if (storage !== ctx.storage || registry !== ctx.registry) throw Error('cross-host storage');
              calls.push([name, 'openLast']);
              state.enabled.back = true;
              for (const notify of listeners) notify();
            },
            restart(ctx) { return new Promise((_, reject) => {
              ctx.signal.addEventListener('abort', () => reject(new Error('private name')), {once: true});
              calls.push([name, 'restart']);
            }); }};
          const compiler = name === 'studio' ? {buildRun() { calls.push([name, 'buildRun']); }} : null;
          window.testHosts[name] = {canvas, listeners, mounted: mountEmulatorControls(root, {
            state: {read: () => state, subscribe: fn => { listeners.add(fn); return () => listeners.delete(fn); }},
            actions, compiler, registry, storage
          })};
        }
      });
      const studio = page.locator('#studio'), standalone = page.locator('#standalone');
      const button = (root, name) => root.getByRole('button', {name, exact: true});
      const press = b => mobile ? b.tap() : b.click();
      assert.equal(await page.locator('iframe').count(), 0);
      assert(await button(studio, 'Atrás Android').isDisabled());
      assert(await button(standalone, 'Compilar y abrir').isDisabled());
      assert.equal(await button(standalone, 'DEX avanzado').getAttribute('title'), 'No disponible en este modo');
      await press(button(studio, 'Abrir última APK'));
      await press(button(studio, 'Atrás Android'));
      assert(await button(standalone, 'Atrás Android').isDisabled());
      await press(button(studio, 'Compilar y abrir'));
      await press(button(studio, 'Reiniciar'));
      assert(await button(studio, 'Compilar y abrir').isDisabled());
      const result = await page.evaluate(() => {
        const {canvas, listeners, mounted} = testHosts.studio;
        mounted.dispose();
        mounted.dispose();
        return [listeners.size, canvas === document.querySelector('#studio canvas'), calls];
      });
      assert.deepEqual(result, [0, true, [['studio', 'openLast'], ['studio', 'back'],
        ['studio', 'buildRun'], ['studio', 'restart']]]);
      assert.equal(await studio.getByRole('toolbar').count(), 0);
      await press(button(standalone, 'Abrir última APK'));
      await press(button(standalone, 'Atrás Android'));
      assert.deepEqual(await page.evaluate(() => calls.slice(-2)), [['standalone', 'openLast'], ['standalone', 'back']]);
      assert.equal(await page.evaluate(() => {
        const host=testHosts.standalone; host.mounted.dispose(); return host.listeners.size;
      }),0);
      assert.equal(await standalone.getByRole('toolbar').count(),0);
      await page.evaluate(async () => {
        const {montarSuperficieAndroid}=await import('/android-superficie.mjs');
        const {resumenLimitacionesAndroid}=await import('/shared-emulator.mjs');
        const sensible='SECRET/GUEST-DATA';
        const modelo={
          ejecucion:{
            diagnosticos:[{categoria:'api-aproximada',detalle:sensible},
              {categoria:'api-aproximada'},{categoria:'api-rechazada'},null],
            intentosNativos:[{estado:'fallida',ruta:sensible},{estado:'ausente'}],
            cortes:[{tipo:'limite_pasos',dato:sensible}],
            error:sensible,
            consola:[{secuencia:1,origen:'Log.i',texto:'fixture guest <b>literal</b>'},{secuencia:2,origen:'Log.e',texto:'fixture guest error'}],
            capturas:[{texto:sensible}],
          },
        };
        if(resumenLimitacionesAndroid(modelo).length!==5 ||
          resumenLimitacionesAndroid({ejecucion:{diagnosticos:[{categoria:sensible}],error:{mensaje:sensible}}}).length)
          throw Error('Unexpected diagnostics classification');
        window.surfaces={}; window.sesionesTransporte=[];
        for (const nombre of ['studio','standalone']) {
          const root=document.getElementById(nombre);
          window.surfaces[nombre]=montarSuperficieAndroid(root,{
            clave:nombre,obtenerReferencia:()=>nombre,pintar:()=>null,vistaEnPunto:()=>null,
            transporte:{
              abrir:({sesion,referencia,signal})=>{
                if(sesion!==nombre+'-1'||referencia!==nombre||signal.aborted)throw Error('Contrato de apertura incorrecto');
                sesionesTransporte.push(['abrir',sesion]);
                return nombre==='studio'?modelo:{};
              },
              orden:()=>({}),
              cerrar:({sesion})=>{
                if(sesion!==nombre+'-1')throw Error('Cierre cruzado');
                sesionesTransporte.push(['cerrar',sesion]);
              },
            },
          });
        }
      });
      const avisos = studio.locator('.apkc-abrir-limitaciones');
      assert(!(await avisos.isVisible()));
      await press(button(studio, 'Abrir APK'));
      await press(button(standalone, 'Abrir APK'));
      await press(button(studio, 'Limitaciones (5)'));
      const resumen=studio.getByRole('region',{name:'Limitaciones de esta sesión'});
      assert.equal(await resumen.locator('li').count(),5);
      assert(!(await standalone.locator('.apkc-abrir-limitaciones').isVisible()));
      assert(!(await page.locator('body').textContent()).includes('SECRET/GUEST-DATA'));
      await press(button(studio, 'Limitaciones (5)'));
      const guest=studio.locator('.apkc-registro-invitado');
      assert.equal(await guest.locator('pre').textContent(),'');
      await press(guest.locator('summary'));
      await guest.locator('pre').getByText(/fixture guest/).waitFor();
      assert.equal(await guest.locator('b').count(),0);
      assert.equal(await guest.locator('pre').textContent(),'1 [Log.i] fixture guest <b>literal</b>\n2 [Log.e] fixture guest error');
      assert(!(await page.locator('body').textContent()).includes('SECRET/GUEST-DATA'));
      await guest.locator('select').selectOption('error');
      assert.equal(await guest.locator('pre').textContent(),'2 [Log.e] fixture guest error');
      assert(!(await standalone.locator('.apkc-registro-invitado').isVisible()));
      await press(guest.locator('summary'));
      await press(button(studio, 'Limitaciones (5)'));
      await page.evaluate(()=>surfaces.studio.visible(false));
      assert(!(await resumen.isVisible()));
      assert(!(await avisos.isVisible()));
      await page.evaluate(()=>surfaces.studio.visible(true));
      await press(button(studio, 'Limitaciones (5)'));
      assert(await resumen.isVisible());
      await press(button(studio, 'Cerrar Android'));
      assert(!(await resumen.isVisible()));
      assert(!(await avisos.isVisible()));
      await press(guest.locator('summary'));
      assert.equal(await guest.locator('pre').textContent(),'2 [Log.e] fixture guest error');
      await page.evaluate(()=>surfaces.studio.dispose());
      assert.equal(await guest.count(),0);
      assert.equal(await avisos.count(),0);
      await page.evaluate(()=>surfaces.standalone.dispose());
      assert.deepEqual(await page.evaluate(()=>sesionesTransporte),[
        ['abrir','studio-1'],['abrir','standalone-1'],['cerrar','studio-1'],['cerrar','standalone-1']
      ]);
      assert.deepEqual(faltantes,[],'ningún import canónico debe fallar');
      assert.deepEqual([...cargados].sort(),[...archivosModulo].sort(),'se usó el grafo real, no un stub');
      console.log('SHARED_ANDROID_LIMITATIONS_CATEGORIES_CLEANUP_OK',mobile?'touch':'desktop');
      await page.close();
      console.log('SHARED_EMULATOR_NO_FRAME_LIFECYCLE_OK', mobile ? 'touch' : 'desktop');
    }
  } finally {
    await browser?.close();
    server.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
