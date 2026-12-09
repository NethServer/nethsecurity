#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

include $(TOPDIR)/rules.mk

PKG_NAME:=ns-waf
PKG_VERSION:=0.0.1
PKG_RELEASE:=1

PKG_BUILD_DIR:=$(BUILD_DIR)/ns-waf-$(PKG_VERSION)

PKG_LICENSE:=GPL-2.0-only

include $(INCLUDE_DIR)/package.mk

define Package/ns-waf
  SECTION:=base
  CATEGORY:=NethSecurity
  TITLE:=ModSecurity web application firewall for nginx
  URL:=https://github.com/NethServer/nethsecurity/
  DEPENDS:=+nginx-mod-modsecurity +python3-requests +python3-uci +python3-nethsec
  PKGARCH:=all
endef

define Package/ns-waf/description
  ModSecurity v3 web application firewall for nginx, configured through
  /etc/config/ns-waf. Downloads the OWASP Core Rule Set at start and
  checks for a new release twice a day.
endef

define Package/ns-waf/postinst
#!/bin/sh
if [ -z "$${IPKG_INSTROOT}" ]; then
  /etc/init.d/cron restart
fi
exit 0
endef

define Package/ns-waf/prerm
#!/bin/sh
if [ -z "$${IPKG_INSTROOT}" ]; then
  crontab -l | grep -v "/etc/init.d/ns-waf" | crontab -
  rm -f /etc/nginx/conf.d/modsecurity.conf
  if [ -z "$$(uci changes nginx)" ]; then
    /etc/init.d/nginx reload
  fi
fi
exit 0
endef

define Package/ns-waf/conffiles
/etc/config/ns-waf
/etc/modsecurity/modsecurity.conf
endef

# this is required, otherwise compile will fail
define Build/Compile
endef

define Package/ns-waf/install
	$(INSTALL_DIR) $(1)/usr/libexec $(1)/etc/config $(1)/etc/init.d $(1)/etc/uci-defaults $(1)/etc/modsecurity $(1)/etc/rsyslog.d/rules.d
	$(INSTALL_BIN) ./files/libexec/ns-waf-update.py $(1)/usr/libexec/ns-waf-update
	$(INSTALL_CONF) ./files/config/ns-waf $(1)/etc/config/ns-waf
	$(INSTALL_BIN) ./files/init.d/ns-waf $(1)/etc/init.d/ns-waf
	$(INSTALL_BIN) ./files/uci-defaults/99-ns-waf $(1)/etc/uci-defaults/99-ns-waf
	$(INSTALL_CONF) ./files/modsecurity/modsecurity.conf $(1)/etc/modsecurity/modsecurity.conf
	$(INSTALL_DATA) ./files/rsyslog/ns-waf.conf $(1)/etc/rsyslog.d/rules.d/ns-waf.conf
	$(INSTALL_DIR) $(1)/usr/libexec/rpcd $(1)/usr/share/rpcd/acl.d
	$(INSTALL_BIN) ./files/rpcd/ns.waf $(1)/usr/libexec/rpcd/ns.waf
	$(INSTALL_DATA) ./files/rpcd/ns.waf.json $(1)/usr/share/rpcd/acl.d/ns.waf.json
endef

$(eval $(call BuildPackage,ns-waf))
