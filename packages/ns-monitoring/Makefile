#
# Copyright (C) 2026 Nethesis S.r.l.
# SPDX-License-Identifier: GPL-2.0-only
#

include $(TOPDIR)/rules.mk
 
PKG_NAME:=ns-monitoring
# renovate: datasource=github-tags depName=nethserver/nethsecurity-monitoring
PKG_VERSION:=1.2.1
PKG_RELEASE:=2

PKG_SOURCE_PROTO:=git
PKG_SOURCE_URL:=https://github.com/nethserver/nethsecurity-monitoring.git
PKG_SOURCE_VERSION:=v$(PKG_VERSION)
PKG_SOURCE_SUBDIR:=nethsecurity-monitoring-$(PKG_SOURCE_VERSION)
PKG_BUILD_DIR:=$(BUILD_DIR)/$(PKG_SOURCE_SUBDIR)
PKG_MIRROR_HASH:=skip

PKG_MAINTAINER:=Tommaso Bailetti <tommaso.bailetti@nethesis.it>
PKG_LICENSE:=GPL-3.0-only

PKG_BUILD_DEPENDS:=golang/host
PKG_BUILD_PARALLEL:=1
PKG_BUILD_FLAGS:=no-mips16

GO_PKG:=github.com/nethserver/nethsecurity-monitoring
GO_PKG_BUILD_PKG:= \
	$(GO_PKG)/cmd/ns-flows \
	$(GO_PKG)/cmd/ns-stats
GO_PKG_INSTALL_BIN_PATH:=/usr/sbin

include $(INCLUDE_DIR)/package.mk
include $(TOPDIR)/feeds/packages/lang/golang/golang-package.mk

# ns-flows and ns-stats come from the external repo, ns-monitoring from files/src
define Build/Compile
	$(call GoPackage/Build/Compile)
	cd ./files/src && $(GO_PKG_VARS) go build $(GO_PKG_INSTALL_ARGS) \
		-o $(GO_PKG_BUILD_BIN_DIR)/ns-monitoring ./cmd/ns-monitoring
endef

define Package/ns-monitoring
	SECTION:=base
	CATEGORY:=NethServer
	TITLE:=Nethsecurity Monitoring
	URL:=https://github.com/nethserver/nethsecurity-monitoring
	DEPENDS:=$(GO_ARCH_DEPENDS) netifyd
endef

define Package/ns-monitoring/conffiles
/etc/config/ns-flows
/etc/config/ns-stats
endef

define Package/ns-monitoring/install
	$(call GoPackage/Package/Install/Bin,$(1))
	# configuration files
	$(INSTALL_DIR) $(1)/etc/config
	$(INSTALL_CONF) ./files/ns-flows.conf $(1)/etc/config/ns-flows
	$(INSTALL_CONF) ./files/ns-stats.conf $(1)/etc/config/ns-stats
	# init scripts
	$(INSTALL_DIR) $(1)/etc/init.d
	$(INSTALL_BIN) ./files/ns-flows.init $(1)/etc/init.d/ns-flows
	$(INSTALL_BIN) ./files/ns-stats.init $(1)/etc/init.d/ns-stats
	$(INSTALL_BIN) ./files/ns-monitoring.initd $(1)/etc/init.d/ns-monitoring
	# startup and crons
	$(INSTALL_DIR) $(1)/etc/uci-defaults
	$(INSTALL_BIN) ./files/99-ns-stats $(1)/etc/uci-defaults/99-ns-stats
	# netifyd configuration
	$(INSTALL_DIR) $(1)/etc/netifyd
	$(INSTALL_DIR) $(1)/etc/netifyd/plugins.d
	## ns-flows
	$(INSTALL_CONF) ./files/netifyd/plugins.d/10-ns-flows.conf $(1)/etc/netifyd/plugins.d/10-ns-flows.conf
	$(INSTALL_CONF) ./files/netifyd/netify-ns-flows-sink.json $(1)/etc/netifyd/netify-ns-flows-sink.json
	$(INSTALL_CONF) ./files/netifyd/netify-ns-flows-proc.json $(1)/etc/netifyd/netify-ns-flows-proc.json
	## ns-stats
	$(INSTALL_CONF) ./files/netifyd/plugins.d/10-ns-stats.conf $(1)/etc/netifyd/plugins.d/10-ns-stats.conf
	$(INSTALL_CONF) ./files/netifyd/netify-ns-stats-proc.json $(1)/etc/netifyd/netify-ns-stats-proc.json
	$(INSTALL_CONF) ./files/netifyd/netify-ns-stats-sink.json $(1)/etc/netifyd/netify-ns-stats-sink.json
	## ns-monitoring
	$(INSTALL_CONF) ./files/netifyd/plugins.d/10-ns-monitoring.conf $(1)/etc/netifyd/plugins.d/10-ns-monitoring.conf
	$(INSTALL_CONF) ./files/netifyd/netify-ns-monitoring-proc.json $(1)/etc/netifyd/netify-ns-monitoring-proc.json
	$(INSTALL_CONF) ./files/netifyd/netify-ns-monitoring-sink.json $(1)/etc/netifyd/netify-ns-monitoring-sink.json
	# additional binaries
	$(INSTALL_DIR) $(1)/usr/bin
	$(INSTALL_BIN) ./files/ns-stats-cleanup $(1)/usr/bin/ns-stats-cleanup
endef

define Package/ns-monitoring/postinst
#!/bin/sh
if [ -z "$${IPKG_INSTROOT}" ]; then
	/etc/init.d/netifyd restart
fi
exit 0
endef

define Package/ns-monitoring/prerm
#!/bin/sh
if [ -z "$${IPKG_INSTROOT}" ]; then
	crontab -l | grep -v "/usr/bin/ns-stats-cleanup" | sort | uniq | crontab -
fi
exit 0
endef

$(eval $(call GoBinPackage,ns-monitoring))
$(eval $(call BuildPackage,ns-monitoring))
