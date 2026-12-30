package printer

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strings"
	"sync"
)

//go:embed errors_fr.tsv.gz
var errorsGz []byte

var errorTexts = sync.OnceValue(func() map[string]string {
	m := make(map[string]string, 8500)
	zr, err := gzip.NewReader(bytes.NewReader(errorsGz))
	if err != nil {
		return m
	}
	sc := bufio.NewScanner(zr)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "\t"); ok {
			m[k] = v
		}
	}
	return m
})

var stateLabels = map[string]string{
	"RUNNING": "Impression en cours",
	"PAUSE":   "En pause",
	"FINISH":  "Impression terminée",
	"FAILED":  "Impression interrompue",
	"PREPARE": "Préparation",
	"SLICING": "Découpage",
	"INIT":    "Initialisation",
	"IDLE":    "En veille",
}

var speedLabels = map[int]string{1: "Silencieux", 2: "Standard", 3: "Sport", 4: "Ludicrous"}

// Étapes stg_cur, d'après Bambu Studio et ha-bambulab.
var stageLabels = map[int]string{
	1: "Nivellement du plateau", 2: "Préchauffage du plateau", 3: "Compensation des vibrations",
	4: "Changement de filament", 5: "Pause programmée", 6: "Pause : filament épuisé",
	7: "Chauffe de la buse", 8: "Calibration de l'extrusion", 9: "Analyse du plateau",
	10: "Inspection de la première couche", 11: "Identification du plateau",
	12: "Calibration du micro-lidar", 13: "Mise à l'origine", 14: "Nettoyage de la buse",
	15: "Contrôle de la température", 16: "Pause demandée", 17: "Pause : capot avant tombé",
	18: "Calibration du micro-lidar", 19: "Calibration du débit",
	20: "Pause : température de buse anormale", 21: "Pause : température du plateau anormale",
	22: "Déchargement du filament", 23: "Pause : perte de pas", 24: "Chargement du filament",
	25: "Calibration du bruit moteur", 26: "Pause : AMS déconnecté",
	27: "Pause : ventilateur du hotend trop lent", 28: "Pause : température de la chambre",
	29: "Refroidissement de la chambre", 30: "Pause programmée",
	32: "Pause : buse couverte de filament", 33: "Pause : erreur du coupe-filament",
	34: "Pause : défaut de première couche", 35: "Pause : buse bouchée",
	36: "Contrôle de précision", 37: "Calibration de précision", 38: "Contrôle de précision",
	39: "Calibration du décalage de buse", 40: "Nivellement à chaud",
	41: "Contrôle de l'attache rapide", 42: "Contrôle de la porte et du capot",
	44: "Contrôle du plateau", 47: "Nivellement, phase 1", 48: "Nivellement, phase 2",
	49: "Chauffe de la chambre", 50: "Refroidissement du plateau",
	51: "Lignes de calibration", 52: "Contrôle du filament", 53: "Calibration de la caméra",
	54: "Attente de la température du plateau", 55: "Contrôle de position du filament",
	56: "Calibration du coupe-filament", 57: "Mesure de la surface",
	58: "Préconditionnement thermique", 63: "Stabilisation de la chambre",
	64: "Préparation du hotend", 65: "Calibration de la détection d'amas",
	66: "Purification de l'air", 69: "Refroidissement de la buse",
	72: "Détection du hotend", 73: "Contrôle d'alignement du plateau",
	74: "Recherche d'objets sur le plateau", 75: "Recherche d'objets sous le plateau",
	76: "Pré-extrusion", 77: "Préparation de l'AMS",
}
