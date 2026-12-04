package main

import (
	"fmt"
	"math"
)

// servicioDalvik representa una instancia de android.app.Service en el proceso emulado. El mapa
// vive en programaDalvik para que las pantallas creadas al navegar compartan el mismo servicio.
type servicioDalvik struct {
	clase          string
	instancia      *objetoDalvik
	binder         *objetoDalvik
	construido     bool
	creando        bool
	creado         bool
	bindPreparado  bool
	iniciada       bool
	ultimoIDInicio int32
	ligados        map[*objetoDalvik]bool
}

type vinculoServicioDalvik struct {
	conexion   *objetoDalvik
	componente *objetoDalvik
	binder     *objetoDalvik
}

const servicioDeConexion = "emulador.servicio"

func (m *maquinaDalvik) servicioExplicito(intent any) (*servicioDalvik, bool, error) {
	intentObj, ok := intent.(*objetoDalvik)
	if !ok || intentObj == nil || intentObj.clase != "Landroid/content/Intent;" || intentObj.intentClase == "" {
		return nil, false, nil
	}
	clase := intentObj.intentClase
	if m == nil || m.prog == nil || m.prog.clases[clase] == nil ||
		m.prog.serviciosDeclarados == nil || !m.prog.serviciosDeclarados[clase] {
		return nil, false, nil
	}
	objetoTemporal := &objetoDalvik{clase: clase, campos: map[string]any{}}
	if !m.esDe(objetoTemporal, "Landroid/app/Service;") {
		return nil, false, nil
	}
	if m.prog.servicios == nil {
		m.prog.servicios = map[string]*servicioDalvik{}
	}
	servicio := m.prog.servicios[clase]
	if servicio == nil {
		servicio = &servicioDalvik{clase: clase,
			instancia: &objetoDalvik{clase: clase, campos: map[string]any{}},
			ligados:   map[*objetoDalvik]bool{}}
		m.prog.servicios[clase] = servicio
	}
	if !servicio.construido {
		// Se marca antes de entrar en el constructor para cortar una recursión accidental. El objeto
		// queda en el registro del proceso desde antes de ejecutar código de la app.
		servicio.construido = true
		if ctor := m.buscaMetodo(clase, "<init>", "()V"); ctor != nil {
			if _, err := m.ejecutaCuerpo(clase, ctor, []any{servicio.instancia}, []string{clase}); err != nil {
				delete(m.prog.servicios, clase)
				return nil, false, fmt.Errorf("constructor de servicio %s: %w", claseCorta(clase), err)
			}
		}
	}
	if !servicio.creado && !servicio.creando {
		servicio.creando = true
		if metodo := m.buscaMetodo(clase, "onCreate", "()V"); metodo != nil {
			if _, err := m.ejecutaCuerpo(clase, metodo, []any{servicio.instancia}, []string{clase}); err != nil {
				servicio.creando = false
				return nil, false, fmt.Errorf("%s.onCreate: %w", claseCorta(clase), err)
			}
		}
		servicio.creando = false
		servicio.creado = true
	}
	return servicio, true, nil
}

func componenteDeServicio(m *maquinaDalvik, clase string) *objetoDalvik {
	paquete := ""
	if m != nil && m.tabla != nil {
		paquete = m.tabla.nombrePaquete
	}
	return &objetoDalvik{clase: "Landroid/content/ComponentName;", campos: map[string]any{
		"componente.paquete": cadenaObjeto(paquete),
		"componente.clase":   cadenaObjeto(claseCorta(clase)),
	}}
}

// iniciaServicio ejecuta onCreate una sola vez y luego onStartCommand con un startId incremental.
// Devuelve ComponentName nulo si el Intent no apunta a un Service declarado en el manifiesto.
func (m *maquinaDalvik) iniciaServicio(intent any) (*objetoDalvik, bool, error) {
	servicio, valido, err := m.servicioExplicito(intent)
	if err != nil || !valido {
		return nil, valido, err
	}
	if servicio.ultimoIDInicio == math.MaxInt32 {
		return nil, true, fmt.Errorf("se agotó el startId de %s", claseCorta(servicio.clase))
	}
	servicio.ultimoIDInicio++
	servicio.iniciada = true
	if metodo := m.buscaMetodo(servicio.clase, "onStartCommand", "(Landroid/content/Intent;II)I"); metodo != nil {
		args := []any{servicio.instancia, intent, int32(0), servicio.ultimoIDInicio}
		tipos := []string{servicio.clase, "Landroid/content/Intent;", "I", "I"}
		if _, err := m.ejecutaCuerpo(servicio.clase, metodo, args, tipos); err != nil {
			return nil, true, fmt.Errorf("%s.onStartCommand: %w", claseCorta(servicio.clase), err)
		}
	}
	return componenteDeServicio(m, servicio.clase), true, nil
}

// ligaServicio prepara onBind y difiere onServiceConnected hasta después de onResume. La respuesta
// del callback contiene el binder que el Service realmente devolvió, conservando su identidad.
func (m *maquinaDalvik) ligaServicio(intent any, conexion *objetoDalvik) (bool, error) {
	servicio, valido, err := m.servicioExplicito(intent)
	if err != nil || !valido {
		return false, err
	}
	if conexion == nil {
		return false, nil
	}
	if servicio.ligados[conexion] {
		return true, nil
	}
	if !servicio.bindPreparado {
		if metodo := m.buscaMetodo(servicio.clase, "onBind", "(Landroid/content/Intent;)Landroid/os/IBinder;"); metodo != nil {
			valor, err := m.ejecutaCuerpo(servicio.clase, metodo,
				[]any{servicio.instancia, intent}, []string{servicio.clase, "Landroid/content/Intent;"})
			if err != nil {
				return false, fmt.Errorf("%s.onBind: %w", claseCorta(servicio.clase), err)
			}
			servicio.binder, _ = valor.(*objetoDalvik)
		}
		servicio.bindPreparado = true
	}
	servicio.ligados[conexion] = true
	if conexion.campos == nil {
		conexion.campos = map[string]any{}
	}
	conexion.campos[servicioDeConexion] = servicio
	m.registraConexion(conexion)
	m.vinculosServicioPendientes = append(m.vinculosServicioPendientes, vinculoServicioDalvik{
		conexion: conexion, componente: componenteDeServicio(m, servicio.clase), binder: servicio.binder,
	})
	return true, nil
}

func (m *maquinaDalvik) desligaServicio(conexion *objetoDalvik) {
	if conexion == nil {
		return
	}
	if servicio, ok := conexion.campos[servicioDeConexion].(*servicioDalvik); ok && servicio != nil {
		delete(servicio.ligados, conexion)
	}
	delete(conexion.campos, servicioDeConexion)
	for i, vinculo := range m.vinculosServicioPendientes {
		if vinculo.conexion == conexion {
			m.vinculosServicioPendientes = append(m.vinculosServicioPendientes[:i], m.vinculosServicioPendientes[i+1:]...)
			break
		}
	}
	m.desregistraConexion(conexion)
}

func (m *maquinaDalvik) entregaVinculosServicio() error {
	pendientes := m.vinculosServicioPendientes
	m.vinculosServicioPendientes = nil
	for _, vinculo := range pendientes {
		if vinculo.conexion == nil || vinculo.conexion.campos[conexionLigada] != true {
			continue
		}
		metodo := m.buscaMetodo(vinculo.conexion.clase, "onServiceConnected",
			"(Landroid/content/ComponentName;Landroid/os/IBinder;)V")
		if metodo == nil {
			continue
		}
		args := []any{vinculo.conexion, vinculo.componente, vinculo.binder}
		tipos := []string{vinculo.conexion.clase, "Landroid/content/ComponentName;", "Landroid/os/IBinder;"}
		if _, err := m.ejecutaCuerpo(vinculo.conexion.clase, metodo, args, tipos); err != nil {
			return fmt.Errorf("%s.onServiceConnected: %w", claseCorta(vinculo.conexion.clase), err)
		}
	}
	return nil
}
