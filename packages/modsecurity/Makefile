#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

include $(TOPDIR)/rules.mk

PKG_NAME:=modsecurity
# renovate: datasource=github-releases depName=owasp-modsecurity/ModSecurity
PKG_VERSION:=3.0.17
PKG_RELEASE:=1

PKG_SOURCE:=modsecurity-v$(PKG_VERSION).tar.gz
PKG_SOURCE_URL:=https://github.com/owasp-modsecurity/ModSecurity/releases/download/v$(PKG_VERSION)/
PKG_HASH:=f283b33d5c21130fd3a15c84a93a1abe12bd1949edaf44288b12af571b671a50
PKG_BUILD_DIR:=$(BUILD_DIR)/modsecurity-v$(PKG_VERSION)

PKG_LICENSE:=Apache-2.0
PKG_LICENSE_FILES:=LICENSE

PKG_BUILD_PARALLEL:=1
PKG_INSTALL:=1

include $(INCLUDE_DIR)/package.mk

define Package/libmodsecurity
  SECTION:=libs
  CATEGORY:=Libraries
  TITLE:=ModSecurity v3 web application firewall library
  URL:=https://github.com/owasp-modsecurity/ModSecurity
  DEPENDS:=+libstdcpp +libpcre2 +yajl +libxml2 +lmdb +libcurl
endef

define Package/modsecurity
  SECTION:=net
  CATEGORY:=Network
  TITLE:=ModSecurity v3 web application firewall for nginx
  URL:=https://github.com/owasp-modsecurity/ModSecurity
  DEPENDS:=+nginx-mod-modsecurity +python3-requests +python3-uci
endef

define Package/modsecurity/description
  ModSecurity v3 web application firewall for nginx, configured through
  /etc/config/modsecurity. Downloads the OWASP Core Rule Set at start and
  checks for a new release twice a day.
endef

define Package/modsecurity/postinst
#!/bin/sh
if [ -z "$${IPKG_INSTROOT}" ]; then
  /etc/init.d/cron restart
fi
exit 0
endef

define Package/modsecurity/prerm
#!/bin/sh
if [ -z "$${IPKG_INSTROOT}" ]; then
  crontab -l | grep -v "/etc/init.d/modsecurity" | crontab -
  rm -f /etc/nginx/conf.d/modsecurity.conf
  if [ -z "$$(uci changes nginx)" ]; then
    /etc/init.d/nginx reload
  fi
fi
exit 0
endef

CONFIGURE_ARGS += \
	--disable-static \
	--disable-examples \
	--with-pcre2=$(STAGING_DIR)/usr \
	--with-yajl=$(STAGING_DIR)/usr \
	--with-libxml=$(STAGING_DIR)/usr \
	--with-lmdb=$(STAGING_DIR)/usr \
	--with-curl=$(STAGING_DIR)/usr \
	--without-lua \
	--without-maxmind \
	--without-geoip \
	--without-ssdeep

define Build/InstallDev
	$(INSTALL_DIR) $(1)/usr/include $(1)/usr/lib
	$(CP) $(PKG_INSTALL_DIR)/usr/include/modsecurity $(1)/usr/include/
	$(CP) $(PKG_INSTALL_DIR)/usr/lib/libmodsecurity.so* $(1)/usr/lib/
endef

define Package/modsecurity/conffiles
/etc/config/modsecurity
/etc/modsecurity/modsecurity.conf
endef

define Package/libmodsecurity/install
	$(INSTALL_DIR) $(1)/usr/lib
	$(CP) $(PKG_INSTALL_DIR)/usr/lib/libmodsecurity.so.* $(1)/usr/lib/
endef

define Package/modsecurity/install
	$(INSTALL_DIR) $(1)/usr/libexec $(1)/etc/config $(1)/etc/init.d $(1)/etc/uci-defaults $(1)/etc/modsecurity $(1)/etc/rsyslog.d/rules.d
	$(INSTALL_BIN) ./files/libexec/modsecurity-update.py $(1)/usr/libexec/modsecurity-update
	$(INSTALL_CONF) ./files/config/modsecurity $(1)/etc/config/modsecurity
	$(INSTALL_BIN) ./files/init.d/modsecurity $(1)/etc/init.d/modsecurity
	$(INSTALL_BIN) ./files/uci-defaults/99-modsecurity $(1)/etc/uci-defaults/99-modsecurity
	$(INSTALL_CONF) ./files/modsecurity/modsecurity.conf $(1)/etc/modsecurity/modsecurity.conf
	$(INSTALL_DATA) $(PKG_BUILD_DIR)/unicode.mapping $(1)/etc/modsecurity/
	$(INSTALL_DATA) ./files/rsyslog/modsecurity.conf $(1)/etc/rsyslog.d/rules.d/modsecurity.conf
endef

$(eval $(call BuildPackage,libmodsecurity))
$(eval $(call BuildPackage,modsecurity))
