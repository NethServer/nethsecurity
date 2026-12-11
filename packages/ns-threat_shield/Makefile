#
# Copyright (C) 2022 Nethesis
#
# This is free software, licensed under the GNU General Public License v3.
#

include $(TOPDIR)/rules.mk
 
PKG_NAME:=ns-threat_shield
PKG_VERSION:=1.2.0
PKG_RELEASE:=1
 
PKG_BUILD_DIR:=$(BUILD_DIR)/ns-threat_shield-$(PKG_VERSION)

PKG_MAINTAINER:=Giacomo Sanchietti <giacomo.sanchietti@nethesis.it>
PKG_LICENSE:=GPL-3.0-only

include $(INCLUDE_DIR)/package.mk
 
define Package/ns-threat_shield
	SECTION:=base
	CATEGORY:=NethSecurity
	TITLE:=Threat shield block list
	URL:=https://github.com/NethServer/nethsecurity/
	DEPENDS:=+wget-ssl +adblock +jq +ns-api +fail2ban +curl
	EXTRA_DEPENDS:=adblock (>=4.5.3), ns-api (>=3.6.2)
	PKGARCH:=all
endef
 
define Package/ns-threat_shield/description
	Download and apply block lists
endef

# this is required, otherwise compile will fail
define Build/Compile
endef

define Package/ns-threat_shield/install
	$(INSTALL_DIR) $(1)/usr/sbin
	$(INSTALL_DIR) $(1)/etc/uci-defaults
	$(INSTALL_DIR) $(1)/etc/banip
	$(INSTALL_DIR) $(1)/usr/share/ns-plug/hooks/register
	$(INSTALL_DIR) $(1)/usr/share/ns-plug/hooks/unregister
	$(INSTALL_DIR) $(1)/usr/libexec/ns-api/post-commit
	$(INSTALL_DIR) $(1)/usr/libexec/ns-api/pre-commit
	$(INSTALL_DIR) $(1)/usr/libexec
	$(INSTALL_BIN) ./files/ts-dns $(1)/usr/sbin/ts-dns
	$(INSTALL_BIN) ./files/ts-ip $(1)/usr/sbin/ts-ip
	$(INSTALL_BIN) ./files/ts-fail2ban $(1)/usr/libexec/ts-fail2ban
	$(INSTALL_BIN) ./files/ts-fail2ban-allowed.py $(1)/usr/libexec/ts-fail2ban-allowed
	$(INSTALL_BIN) ./files/ts-insights-hook $(1)/usr/libexec/ts-insights-hook
	$(INSTALL_BIN) ./files/20_threat_shield $(1)/etc/uci-defaults
	$(INSTALL_BIN) ./files/ts-dns.hook $(1)/usr/share/ns-plug/hooks/register/90ts-dns
	$(INSTALL_BIN) ./files/ts-dns.hook $(1)/usr/share/ns-plug/hooks/unregister/90ts-dns
	$(INSTALL_BIN) ./files/ts-ip.hook $(1)/usr/share/ns-plug/hooks/register/80ts-ip
	$(INSTALL_BIN) ./files/ts-ip.hook $(1)/usr/share/ns-plug/hooks/unregister/80ts-ip
	$(INSTALL_DIR) $(1)/usr/share/threat_shield
	$(INSTALL_DATA) ./files/nethesis-dns.sources $(1)/usr/share/threat_shield
	$(INSTALL_DATA) ./files/community-dns.sources $(1)/usr/share/threat_shield
	$(INSTALL_DATA) ./files/banip.nethesis.feeds $(1)/etc/banip
	$(INSTALL_BIN) ./files/adjust-banip.py $(1)/usr/libexec/ns-api/post-commit/
	$(INSTALL_BIN) ./files/adjust-fail2ban.py $(1)/usr/libexec/ns-api/post-commit/
	$(INSTALL_BIN) ./files/configure-banip-wans.py $(1)/usr/libexec/ns-api/pre-commit/
	$(INSTALL_BIN) ./files/configure-adblock-devices.py $(1)/usr/libexec/ns-api/pre-commit/
	$(INSTALL_BIN) ./files/adblock-devices-migrate.py $(1)/usr/libexec/ts-dns-migrate-devices
	$(INSTALL_DIR) $(1)/etc/uci-defaults
	$(INSTALL_BIN) ./files/banip-defaults $(1)/etc/uci-defaults/99-nethsec-banip
	$(INSTALL_BIN) ./files/99-nethsec-fail2ban $(1)/etc/uci-defaults/99-nethsec-fail2ban
	$(INSTALL_BIN) ./files/banip-extra-defaults $(1)/etc/uci-defaults/96-nethsec-banip-extra
	$(INSTALL_BIN) ./files/ts-allowurl-migrate $(1)/usr/libexec/ts-allowurl-migrate
	$(INSTALL_BIN) ./files/ts-allowurl-migrate $(1)/etc/uci-defaults/97-nethsec-banip-allowurl
	$(INSTALL_BIN) ./files/97-nethsec-banip-feeds $(1)/etc/uci-defaults/97-nethsec-banip-feeds
	$(INSTALL_BIN) ./files/banip-insights-defaults $(1)/etc/uci-defaults/98-nethsec-banip-insights
	$(INSTALL_BIN) ./files/35_ns-threat_shield $(1)/etc/uci-defaults/35_ns-threat_shield
	$(INSTALL_BIN) ./files/96_ns-threat_shield $(1)/etc/uci-defaults/96_ns-threat_shield
	$(INSTALL_DIR) $(1)/etc/fail2ban/action.d
	$(INSTALL_DIR) $(1)/etc/fail2ban/fail2ban.d
	$(INSTALL_DIR) $(1)/etc/fail2ban/filter.d
	$(INSTALL_DIR) $(1)/etc/fail2ban/jail.d
	$(INSTALL_DATA) ./files/fail2ban/action.d/ns-insights.conf $(1)/etc/fail2ban/action.d/
	$(INSTALL_DATA) ./files/fail2ban/fail2ban.d/ns.local $(1)/etc/fail2ban/fail2ban.d/
	$(INSTALL_DATA) ./files/fail2ban/filter.d/ns-openvpn.conf $(1)/etc/fail2ban/filter.d/
	$(INSTALL_DATA) ./files/fail2ban/filter.d/ns-proxy-auth.conf $(1)/etc/fail2ban/filter.d/
	$(INSTALL_DATA) ./files/fail2ban/filter.d/ns-proxy-scan.conf $(1)/etc/fail2ban/filter.d/
	$(INSTALL_DATA) ./files/fail2ban/filter.d/ns-ssh.conf $(1)/etc/fail2ban/filter.d/
	$(INSTALL_DATA) ./files/fail2ban/filter.d/ns-webui.conf $(1)/etc/fail2ban/filter.d/
	$(INSTALL_DATA) ./files/fail2ban/jail.d/10-ns-threat_shield.conf $(1)/etc/fail2ban/jail.d/
	$(INSTALL_DIR) $(1)/lib/upgrade/keep.d
	$(INSTALL_CONF) ./files/fail2ban.keep $(1)/lib/upgrade/keep.d/ns-threat_shield
	$(INSTALL_DIR) $(1)/etc/hotplug.d/block
	$(INSTALL_BIN) ./files/30-fail2ban $(1)/etc/hotplug.d/block/
	gzip -9n $(1)/usr/share/threat_shield/nethesis-dns.sources
	gzip -9n $(1)/usr/share/threat_shield/community-dns.sources
endef

define Package/ns-threat_shield/postinst
#!/bin/sh
if [ -z "$${IPKG_INSTROOT}" ]; then
  /etc/init.d/banip reload
  /etc/init.d/rsyslog restart
  /etc/init.d/cron restart
fi
exit 0
endef

define Package/ns-threat_shield/prerm
#!/bin/sh
if [ -z "$${IPKG_INSTROOT}" ]; then
	crontab -l | grep -v "/etc/init.d/banip reload" | sort | uniq | crontab -
	crontab -l | grep -v "/etc/init.d/adblock" | sort | uniq | crontab -
fi
exit 0
endef

define Package/ns-threat_shield/postrm
#!/bin/sh
if [ -z "$${IPKG_INSTROOT}" ]; then
    rm -rf /var/ns-dns/
fi
exit 0
endef

$(eval $(call BuildPackage,ns-threat_shield))
