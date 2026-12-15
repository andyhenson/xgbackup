// Package i18n holds the web UI languages. English and French ship now.
// A later language is another catalog entry and a name in Choices.
// Planned later, not in this catalog: the 24 official EU languages, Hindi, and Chinese.
package i18n

import (
	"context"
	"strings"
)

// Choices is the language menu. The label is the name in that language.
var Choices = []struct{ Code, Label string }{
	{"en", "English"},
	{"fr", "Français"},
}

var catalog = map[string]map[string]string{
	"en": en,
	"fr": fr,
}

type ctxKey struct{}

// With stores the language on the request context.
func With(ctx context.Context, lang string) context.Context {
	return context.WithValue(ctx, ctxKey{}, lang)
}

// From returns the language stored by With, or English.
func From(ctx context.Context) string {
	lang, _ := ctx.Value(ctxKey{}).(string)
	if !known(lang) {
		return "en"
	}
	return lang
}

// T returns the phrase for key. A missing phrase falls back to English.
func T(lang, key string) string {
	if m, ok := catalog[lang]; ok {
		if s, ok := m[key]; ok {
			return s
		}
	}
	if s, ok := catalog["en"][key]; ok {
		return s
	}
	return key
}

// Match picks English or French from an Accept-Language header.
// The browser's order is kept. Anything else is English.
func Match(header string) string {
	for _, part := range strings.Split(header, ",") {
		tag := strings.TrimSpace(part)
		if i := strings.IndexByte(tag, ';'); i >= 0 {
			tag = strings.TrimSpace(tag[:i])
		}
		tag = strings.ToLower(tag)
		switch {
		case strings.HasPrefix(tag, "fr"):
			return "fr"
		case strings.HasPrefix(tag, "en"):
			return "en"
		}
	}
	return "en"
}

// Split separates /fr/login into language fr and path /login.
func Split(path string) (lang, rest string, ok bool) {
	for _, choice := range Choices {
		prefix := "/" + choice.Code
		if path == prefix || path == prefix+"/" {
			return choice.Code, "/", true
		}
		if strings.HasPrefix(path, prefix+"/") {
			return choice.Code, path[len(prefix):], true
		}
	}
	return "", path, false
}

func known(lang string) bool {
	_, ok := catalog[lang]
	return ok
}

var en = map[string]string{
	"title.vault":     "XGBackup Vault",
	"menu.main":       "MAIN MENU",
	"login.title":     "LOGIN PAGE",
	"login.user":      "User",
	"login.password":  "Password",
	"login.submit":    "Log in",
	"login.bad":       "user or password was not accepted",
	"nav.back":        "Back",
	"nav.system":      "System",
	"nav.security":    "Configure Security",
	"nav.reboot":      "Reboot",
	"nav.poweroff":    "Poweroff",
	"nav.timezone":    "Configure Timezone & NTP",
	"status.version":  "Version",
	"status.snap":     "Latest snapshot",
	"status.backup":   "Backup status",
	"status.disk":     "Disk status",
	"status.space":    "Disk space",
	"status.good":     "good",
	"status.none":     "none",
	"status.used":     "used",
	"btn.filters":     "Configure IP Filters",
	"btn.vpn":         "Configure VPN",
	"btn.accounts":    "Manage accounts",
	"btn.cloud":       "Manage cloud backups",
	"btn.snapshots":   "Configure Snapshots",
	"btn.view":        "View snapshots",
	"btn.access":      "Configure Access Accounts",
	"btn.upgrade":     "Software upgrade",
	"btn.network":     "Configure Network",
	"btn.password":    "Configure Admin Password",
	"btn.disks":       "Configure Disks",
	"btn.copy":        "Vault copy",
	"btn.monitor":     "Manage monitoring",
	"btn.logout":      "Logout",
	"filter.web":      "Web UI",
	"filter.smb":      "SMB",
	"filter.save":     "Save",
	"filter.custom":   "Custom ranges, one CIDR per line",
	"filter.confirm":  "This list excludes this browser. Save again to confirm.",
	"filter.vpnmiss":  "VPN is not configured",
	"mode.disable":    "Disable",
	"mode.local":      "Local host only",
	"mode.localvpn":   "Local host + VPN only",
	"mode.lanvpn":     "Local LAN + VPN only",
	"mode.any":        "Any IP address",
	"mode.custom":     "Custom",
	"snap.disable":    "Disable snapshots",
	"snap.nightly":    "Nightly snapshot",
	"snap.hourly":     "Hourly snapshot",
	"snap.time":       "Snapshot time",
	"up.disable":      "Disable auto upgrades",
	"up.nightly":      "Nightly upgrade",
	"up.weekly":       "Weekly upgrade",
	"up.time":         "Upgrade window",
	"up.day":          "Day",
	"tz.current":      "Timezone",
	"tz.set":          "Set timezone",
	"ntp.server":      "NTP server",
	"ntp.save":        "Save",
	"ntp.sync":        "Sync Now",
	"time.now":        "Current time",
	"pass.new":        "New password",
	"pass.again":      "New password again",
	"pass.mismatch":   "The two passwords do not match.",
	"pass.short":      "Password must be at least 8 characters.",
	"pass.space":      "Password must not contain spaces.",
	"pass.ok":         "Password updated.",
	"acct.name":       "Account name",
	"acct.add":        "Add",
	"acct.show":       "Show key",
	"acct.empty":      "No backup accounts yet.",
	"mon.enable":      "Upload status to cloud monitoring",
	"mon.note":        "No file data is uploaded, only the status of the backup, snapshots and disks.",
	"mon.device":      "Monitoring device",
	"mon.missing":     "No monitors are listed.",
	"mon.bad":         "Choose a monitor from the list.",
	"mon.account":     "Account",
	"mon.machine":     "Name",
	"mon.namehint":    "Blank uses this machine's hostname.",
	"mon.password":    "Password",
	"mon.keep":        "Leave blank to keep the saved password.",
	"mon.last":        "Last upload",
	"mon.ok":          "OK",
	"stub.vpn":        "WireGuard for offsite clients is not on this page yet. IP filter presets already use a WireGuard address when one exists. See the web stubs note shipped with the package.",
	"stub.access":     "Access rules are still changed with xgbackup access list, xgbackup access setup add, and xgbackup access restore add.",
	"stub.network":    "The address, prefix, gateway, and DNS are still set with xgbackup net set, or from the console menu. If /etc/xgbackup/set-ip exists, that program is run instead.",
	"stub.disks":      "xgbackup init formats or mounts the backup pool. It is not a casual button: it replaces the pool. Run it from a shell when a new disk is ready.",
	"view.empty":      "No snapshots",
	"view.files":      "Files",
	"drop.typebad":    "Choose a drop type.",
	"drop.empty":      "No drop accounts yet.",
	"drop.confirm":    "Delete the selected drop accounts? Snapshots are kept.",
	"drop.none":       "Select an account first.",
	"drop.type":       "Type",
	"drop.tech":       "Uses",
	"drop.state":      "State",
	"drop.on":         "Enabled",
	"drop.off":        "Disabled",
	"drop.edit":       "Edit",
	"drop.delete":     "Delete",
	"drop.ssh":        "SCP/rsync/sync",
	"drop.smb":        "Windows share",
	"drop.cloud":      "Cloud",
	"drop.saved":      "Saved.",
	"drop.finger":     "Key fingerprint",
	"drop.key":        "Public SSH key",
	"drop.keysave":    "Save key",
	"drop.enable":     "Enable",
	"drop.disable":    "Disable",
	"smb.save":        "Save Samba password",
	"access.empty":    "No access accounts yet.",
	"access.confirm":  "Delete this access account?",
	"vpn.empty":       "No VPNs yet.",
	"vpn.ourkey":      "Our public key",
	"vpn.generate":    "Generate key pair",
	"vpn.endpoint":    "Remote address",
	"vpn.address":     "Internal address",
	"vpn.allowed":     "Allowed addresses",
	"vpn.peer":        "Peer public key",
	"vpn.ovpn":        "ovpn file",
	"vpn.cert":        "Certificate",
	"vpn.keyfile":     "Key",
	"vpn.user":        "Username",
	"vpn.server":      "Server address",
	"vpn.confirm":     "Delete this VPN?",
	"net.address":     "Address",
	"net.prefix":      "Prefix",
	"net.gateway":     "Gateway",
	"net.dns":         "DNS",
	"net.dhcp":        "Automatic (DHCP)",
	"net.locked":      "This address is set by /etc/xgbackup/set-ip, so it cannot be edited here.",
	"net.bond":        "Bond these interfaces (active-backup)",
	"net.bondconfirm": "Bond the network interfaces? This can drop the connection.",
	"disk.none":       "No btrfs pool is mounted at /xgback. Choose an empty volume to create one.",
	"disk.create":     "Create",
	"disk.add":        "Add disk",
	"disk.replace":    "Replace disk",
	"disk.old":        "Current disk",
	"disk.confirm":    "This changes the backup disks. Continue?",
	"cloud.gui":       "Set up rclone",
	"cloud.empty":     "No cloud drop accounts yet.",
	"cloud.add":       "Add Cloud",
	"cloud.run":       "Run now. Source name, or empty for every source",
	"cloud.runbtn":    "Run",
	"cloud.daily":     "Daily time (HH:MM or off)",
	"cloud.many":      "This account already has several cloud sources.",
	"cloud.url":       "Git URL",
	"cloud.key":       "SSH key under /etc/xgbackup",
	"cloud.host":      "Host",
	"cloud.user":      "User",
	"cloud.path":      "Path",
	"cloud.params":    "rclone settings, one key = value per line",
}

var fr = map[string]string{
	"title.vault":     "XGBackup Vault",
	"menu.main":       "MENU PRINCIPAL",
	"login.title":     "PAGE DE CONNEXION",
	"login.user":      "Utilisateur",
	"login.password":  "Mot de passe",
	"login.submit":    "Connexion",
	"login.bad":       "utilisateur ou mot de passe refusé",
	"nav.back":        "Retour",
	"nav.system":      "Système",
	"nav.security":    "Configurer la sécurité",
	"nav.reboot":      "Redémarrer",
	"nav.poweroff":    "Éteindre",
	"nav.timezone":    "Configurer fuseau et NTP",
	"status.version":  "Version",
	"status.snap":     "Dernier instantané",
	"status.backup":   "État de la sauvegarde",
	"status.disk":     "État du disque",
	"status.space":    "Espace disque",
	"status.good":     "bon",
	"status.none":     "aucun",
	"status.used":     "utilisé",
	"btn.filters":     "Configurer les filtres IP",
	"btn.vpn":         "Configurer le VPN",
	"btn.accounts":    "Gérer les comptes",
	"btn.cloud":       "Gérer les sauvegardes cloud",
	"btn.snapshots":   "Configurer les instantanés",
	"btn.view":        "Voir les instantanés",
	"btn.access":      "Configurer les comptes d'accès",
	"btn.upgrade":     "Mise à jour logicielle",
	"btn.network":     "Configurer le réseau",
	"btn.password":    "Configurer le mot de passe admin",
	"btn.disks":       "Configurer les disques",
	"btn.copy":        "Copie de coffre",
	"btn.monitor":     "Gérer la surveillance",
	"btn.logout":      "Déconnexion",
	"filter.web":      "Interface web",
	"filter.smb":      "SMB",
	"filter.save":     "Enregistrer",
	"filter.custom":   "Plages personnalisées, un CIDR par ligne",
	"filter.confirm":  "Cette liste exclut ce navigateur. Enregistrez encore pour confirmer.",
	"filter.vpnmiss":  "Le VPN n'est pas configuré",
	"mode.disable":    "Désactiver",
	"mode.local":      "Hôte local seulement",
	"mode.localvpn":   "Hôte local + VPN seulement",
	"mode.lanvpn":     "Réseau local + VPN seulement",
	"mode.any":        "Toute adresse IP",
	"mode.custom":     "Personnalisé",
	"snap.disable":    "Désactiver les instantanés",
	"snap.nightly":    "Instantané chaque nuit",
	"snap.hourly":     "Instantané chaque heure",
	"snap.time":       "Heure de l'instantané",
	"up.disable":      "Désactiver les mises à jour automatiques",
	"up.nightly":      "Mise à jour chaque nuit",
	"up.weekly":       "Mise à jour chaque semaine",
	"up.time":         "Fenêtre de mise à jour",
	"up.day":          "Jour",
	"tz.current":      "Fuseau horaire",
	"tz.set":          "Régler le fuseau horaire",
	"ntp.server":      "Serveur NTP",
	"ntp.save":        "Enregistrer",
	"ntp.sync":        "Synchroniser",
	"time.now":        "Heure actuelle",
	"pass.new":        "Nouveau mot de passe",
	"pass.again":      "Nouveau mot de passe, encore",
	"pass.mismatch":   "Les deux mots de passe ne correspondent pas.",
	"pass.short":      "Le mot de passe doit avoir au moins 8 caractères.",
	"pass.space":      "Le mot de passe ne doit pas contenir d'espace.",
	"pass.ok":         "Mot de passe mis à jour.",
	"acct.name":       "Nom du compte",
	"acct.add":        "Ajouter",
	"acct.show":       "Afficher la clé",
	"acct.empty":      "Aucun compte de sauvegarde.",
	"mon.enable":      "Envoyer l'état vers la surveillance cloud",
	"mon.note":        "Aucune donnée de fichier n'est envoyée, seulement l'état de la sauvegarde, des instantanés et des disques.",
	"mon.device":      "Appareil de surveillance",
	"mon.missing":     "Aucun moniteur n'est listé.",
	"mon.bad":         "Choisissez un moniteur dans la liste.",
	"mon.account":     "Compte",
	"mon.machine":     "Nom",
	"mon.namehint":    "Vide : le nom d'hôte de cette machine.",
	"mon.password":    "Mot de passe",
	"mon.keep":        "Laissez vide pour conserver le mot de passe enregistré.",
	"mon.last":        "Dernier envoi",
	"mon.ok":          "OK",
	"stub.vpn":        "Le VPN WireGuard pour les clients hors site n'est pas encore sur cette page. Les filtres IP utilisent déjà une adresse WireGuard lorsqu'elle existe. Voir la note sur les pages en attente livrée avec le paquet.",
	"stub.access":     "Les accès se règlent encore avec xgbackup access list, xgbackup access setup add et xgbackup access restore add.",
	"stub.network":    "L'adresse, le préfixe, la passerelle et le DNS se règlent encore avec xgbackup net set, ou depuis le menu console. Si /etc/xgbackup/set-ip existe, ce programme est lancé à la place.",
	"stub.disks":      "xgbackup init formate ou monte le disque de sauvegarde. Ce n'est pas un bouton anodin : il remplace le pool. Lancez-le dans un shell lorsqu'un nouveau disque est prêt.",
	"view.empty":      "Aucun instantané",
	"view.files":      "Fichiers",
	"drop.typebad":    "Choisissez un type de dépôt.",
	"drop.empty":      "Aucun compte de dépôt.",
	"drop.confirm":    "Supprimer les comptes de dépôt choisis ? Les instantanés sont conservés.",
	"drop.none":       "Choisissez d'abord un compte.",
	"drop.type":       "Type",
	"drop.tech":       "Utilisé par",
	"drop.state":      "État",
	"drop.on":         "Activé",
	"drop.off":        "Désactivé",
	"drop.edit":       "Modifier",
	"drop.delete":     "Supprimer",
	"drop.ssh":        "SCP/rsync/sync",
	"drop.smb":        "Partage Windows",
	"drop.cloud":      "Cloud",
	"drop.saved":      "Enregistré.",
	"drop.finger":     "Empreinte de la clé",
	"drop.key":        "Clé publique SSH",
	"drop.keysave":    "Enregistrer la clé",
	"drop.enable":     "Activer",
	"drop.disable":    "Désactiver",
	"smb.save":        "Enregistrer le mot de passe Samba",
	"access.empty":    "Aucun compte d'accès.",
	"access.confirm":  "Supprimer ce compte d’accès ?",
	"vpn.empty":       "Aucun VPN.",
	"vpn.ourkey":      "Notre clé publique",
	"vpn.generate":    "Créer une paire de clés",
	"vpn.endpoint":    "Adresse distante",
	"vpn.address":     "Adresse interne",
	"vpn.allowed":     "Adresses autorisées",
	"vpn.peer":        "Clé publique du pair",
	"vpn.ovpn":        "Fichier ovpn",
	"vpn.cert":        "Certificat",
	"vpn.keyfile":     "Clé",
	"vpn.user":        "Nom d'utilisateur",
	"vpn.server":      "Adresse du serveur",
	"vpn.confirm":     "Supprimer ce VPN ?",
	"net.address":     "Adresse",
	"net.prefix":      "Préfixe",
	"net.gateway":     "Passerelle",
	"net.dns":         "DNS",
	"net.dhcp":        "Automatique (DHCP)",
	"net.locked":      "Cette adresse est réglée par /etc/xgbackup/set-ip, elle ne se modifie pas ici.",
	"net.bond":        "Agréger ces interfaces (active-backup)",
	"net.bondconfirm": "Agréger les interfaces réseau ? La connexion peut se couper.",
	"disk.none":       "Aucun pool btrfs n'est monté sur /xgback. Choisissez un volume vide pour en créer un.",
	"disk.create":     "Créer",
	"disk.add":        "Ajouter un disque",
	"disk.replace":    "Remplacer un disque",
	"disk.old":        "Disque actuel",
	"disk.confirm":    "Cela modifie les disques de sauvegarde. Continuer ?",
	"cloud.gui":       "Configurer rclone",
	"cloud.empty":     "Aucun compte de dépôt cloud.",
	"cloud.add":       "Ajouter un cloud",
	"cloud.run":       "Lancer maintenant. Nom de la source, ou vide pour toutes",
	"cloud.runbtn":    "Lancer",
	"cloud.daily":     "Heure quotidienne (HH:MM ou off)",
	"cloud.many":      "Ce compte a déjà plusieurs sources cloud.",
	"cloud.url":       "URL Git",
	"cloud.key":       "Clé SSH sous /etc/xgbackup",
	"cloud.host":      "Hôte",
	"cloud.user":      "Utilisateur",
	"cloud.path":      "Chemin",
	"cloud.params":    "Réglages rclone, une ligne clé = valeur",
}
