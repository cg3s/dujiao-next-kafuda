<template>
  <div class="pb-24 lg:pb-16">
    <!-- Hero -->
    <section class="relative overflow-hidden border-b border-border bg-secondary/40">
      <div class="mx-auto max-w-[1240px] px-4 py-4 sm:py-6 lg:py-10 sm:px-6">
        <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
          <div class="max-w-2xl space-y-1.5 sm:space-y-2.5">
            <div class="flex items-center justify-between gap-2">
              <span class="inline-flex items-center gap-1.5 rounded-full border border-primary/25 bg-primary/10 px-3 py-1 text-xs font-semibold text-primary">
                <MessageSquare class="h-3.5 w-3.5" />
                <span>{{ t('smsVerify.badge') }}</span>
              </span>
              <span
                v-if="userAuthStore.isAuthenticated"
                class="inline-flex items-center gap-1.5 rounded-full border border-border bg-card px-2.5 py-1 text-xs font-medium text-muted-foreground lg:hidden"
              >
                <span>{{ t('smsVerify.yourBalance') }}</span>
                <span class="font-mono font-bold text-foreground">{{ formatPrice(walletBalance, currency) }}</span>
              </span>
            </div>
            <h1 class="text-xl font-extrabold tracking-tight text-foreground sm:text-3xl lg:text-4xl">
              {{ t('smsVerify.title') }}
            </h1>
            <p class="hidden text-sm leading-relaxed text-muted-foreground sm:block">
              {{ t('smsVerify.subtitle') }}
            </p>
          </div>

          <!-- Desktop Guarantee Box -->
          <div class="hidden rounded-2xl border border-border bg-card px-5 py-4 text-xs space-y-1.5 shadow-xs lg:block">
            <div class="font-bold text-foreground">{{ t('smsVerify.guaranteeTitle') }}</div>
            <p class="text-muted-foreground">{{ t('smsVerify.guaranteeDesc') }}</p>
          </div>

          <!-- Mobile Compact Guarantee Strip -->
          <div class="flex items-center gap-2 rounded-xl border border-emerald-500/25 bg-emerald-500/8 px-3 py-2 text-xs text-foreground lg:hidden">
            <ShieldCheck class="h-4 w-4 shrink-0 text-emerald-600 dark:text-emerald-400" />
            <span class="leading-snug">{{ t('smsVerify.mobileGuaranteeShort') }}</span>
          </div>
        </div>
      </div>
    </section>

    <div class="mx-auto max-w-[1240px] px-4 pt-4 sm:px-6 lg:pt-8 space-y-6 lg:space-y-8">
      <!-- Disabled / Empty State -->
      <EmptyState
        v-if="disabled"
        icon="inbox"
        :title="t('smsVerify.disabledTitle')"
        :description="t('smsVerify.disabledDesc')"
        :action-label="t('smsVerify.backToStore')"
        action-to="/products"
      />

      <template v-if="!disabled || allOrdersForMobile.length">
        <!-- Mobile Top Segmented Switcher (Buy / My Numbers) -->
        <div
          v-if="userAuthStore.isAuthenticated && !disabled"
          class="grid grid-cols-2 gap-1.5 rounded-2xl border border-border bg-secondary/70 p-1 lg:hidden"
        >
          <button
            type="button"
            class="flex items-center justify-center gap-1.5 rounded-xl px-3 py-2 text-xs font-bold transition-all"
            :class="mobileTab === 'buy' ? 'bg-card text-foreground shadow-xs' : 'text-muted-foreground'"
            @click="mobileTab = 'buy'"
          >
            <Phone class="h-3.5 w-3.5" />
            <span>{{ t('smsVerify.tabBuy') }}</span>
          </button>
          <button
            type="button"
            class="flex items-center justify-center gap-1.5 rounded-xl px-3 py-2 text-xs font-bold transition-all"
            :class="mobileTab === 'orders' ? 'bg-card text-foreground shadow-xs' : 'text-muted-foreground'"
            @click="mobileTab = 'orders'"
          >
            <ListOrdered class="h-3.5 w-3.5" />
            <span>{{ t('smsVerify.tabMyNumbers') }}</span>
            <span
              v-if="allOrdersForMobile.length > 0"
              class="inline-flex items-center gap-1 rounded-full px-1.5 py-0.5 font-mono text-[11px] font-bold"
              :class="liveOrderCount > 0 ? 'bg-primary/15 text-primary' : 'bg-muted text-muted-foreground'"
            >
              <span
                v-if="liveOrderCount > 0"
                class="h-1.5 w-1.5 rounded-full bg-emerald-500 animate-pulse"
              />
              <span>{{ allOrdersForMobile.length }}</span>
            </span>
          </button>
        </div>

        <!-- Desktop Active Order Live Card (also provides smooth scroll & highlight pulse) -->
        <section
          v-if="activeOrder"
          ref="activeOrderCardRef"
          class="hidden lg:block rounded-2xl border-2 p-6 shadow-sm space-y-4 transition-all duration-300"
          :class="[
            activeOrder.status === 'received'
              ? 'border-emerald-500/40 bg-emerald-500/5'
              : (isActiveOrderLive ? 'border-primary/40 bg-primary/5' : 'border-border bg-secondary/30'),
            activeOrderHighlighted ? 'ring-4 ring-primary/30' : '',
          ]"
        >
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div class="flex items-center gap-3">
              <SmsServiceIcon
                :service-name="activeOrder.service_name"
                :service-code="activeOrder.service_code"
                size="md"
              />
              <div>
                <div class="text-xs text-muted-foreground font-mono">{{ activeOrder.order_no }}</div>
                <TicketServiceAction business="sms" reference-type="sms_order" :reference="activeOrder.order_no" />
                <h2 class="flex flex-wrap items-center gap-2 text-base font-bold text-foreground">
                  <span>{{ activeOrder.service_name }}</span>
                  <span class="text-muted-foreground">·</span>
                  <span class="inline-flex items-center gap-1.5">
                    <SmsCountryFlag
                      :country-name="activeOrder.country_name"
                      :country-code="activeOrder.country_code"
                      size="sm"
                    />
                    <span>{{ activeOrder.country_name }}</span>
                  </span>
                </h2>
              </div>
            </div>
            <span
              class="rounded-full px-3 py-1 text-xs font-bold"
              :class="statusBadgeClass(activeOrder.status)"
            >
              {{ t(`smsVerify.status.${activeOrder.status}`) }}
            </span>
          </div>

          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <!-- Phone number -->
            <div class="rounded-xl border border-border bg-card p-4 space-y-2">
              <div class="text-xs font-medium text-muted-foreground">{{ t('smsVerify.phoneLabel') }}</div>
              <div class="flex items-center justify-between gap-2">
                <span class="font-mono text-xl font-extrabold text-foreground select-all">{{ activeOrder.phone_number || '-' }}</span>
                <Button v-if="activeOrder.phone_number" size="sm" variant="outline" @click="copyText(activeOrder.phone_number, 'phone')">
                  <Check v-if="copiedField === 'phone'" class="h-3.5 w-3.5 text-emerald-500" />
                  <Copy v-else class="h-3.5 w-3.5" />
                  <span class="ml-1">{{ copiedField === 'phone' ? t('common.copied') : t('common.copy') }}</span>
                </Button>
              </div>
            </div>

            <!-- SMS Code -->
            <div class="rounded-xl border border-border bg-card p-4 space-y-2">
              <div class="text-xs font-medium text-muted-foreground">{{ t('smsVerify.codeLabel') }}</div>
              <div class="flex items-center justify-between gap-2">
                <span v-if="activeOrder.sms_code" class="font-mono text-2xl font-extrabold text-emerald-600 dark:text-emerald-400 select-all">
                  {{ activeOrder.sms_code }}
                </span>
                <span v-else class="text-sm text-muted-foreground">
                  {{ isActiveOrderLive ? t('smsVerify.waitingCode') : '-' }}
                </span>
                <Button v-if="activeOrder.sms_code" size="sm" variant="default" @click="copyText(activeOrder.sms_code, 'code')">
                  <Check v-if="copiedField === 'code'" class="h-3.5 w-3.5" />
                  <Copy v-else class="h-3.5 w-3.5" />
                  <span class="ml-1">{{ copiedField === 'code' ? t('common.copied') : t('common.copy') }}</span>
                </Button>
              </div>
            </div>
          </div>

          <div v-if="isActiveOrderLive" class="space-y-2.5 pt-1">
            <div class="h-1.5 w-full overflow-hidden rounded-full bg-secondary">
              <div
                class="h-full rounded-full bg-primary transition-all duration-500"
                :style="{ width: `${expiryProgressPercent}%` }"
              />
            </div>
            <div class="flex flex-wrap items-center justify-between gap-3 text-xs">
              <div class="text-muted-foreground space-x-4">
                <span>{{ t('smsVerify.expiresIn', { time: formatCountdown(expiresRemainingSec) }) }}</span>
                <span v-if="cancelRemainingSec > 0">{{ t('smsVerify.cancelUnlockIn', { time: formatCountdown(cancelRemainingSec) }) }}</span>
              </div>
              <div class="flex items-center gap-2">
                <Button size="sm" variant="outline" :disabled="refreshingOrder" @click="refreshActiveOrder">
                  <RefreshCw class="h-3.5 w-3.5 mr-1" :class="refreshingOrder ? 'animate-spin' : ''" />
                  {{ t('smsVerify.refreshStatus') }}
                </Button>
                <Button
                  size="sm"
                  variant="destructive"
                  :disabled="cancelRemainingSec > 0 || cancelling"
                  @click="handleCancelOrder"
                >
                  {{ cancelling ? t('common.loading') : t('smsVerify.cancelAndRefund') }}
                </Button>
              </div>
            </div>
          </div>
        </section>

        <!-- Mobile "My Numbers" Card Stream (shown on < lg when Orders tab active) -->
        <section
          v-if="userAuthStore.isAuthenticated"
          class="space-y-3 lg:hidden"
          :class="disabled || mobileTab === 'orders' ? 'block' : 'hidden'"
        >
          <div class="flex items-center justify-between gap-2 px-0.5">
            <h2 class="text-sm font-bold text-foreground">{{ t('smsVerify.historyTitle') }}</h2>
            <span class="text-xs text-muted-foreground">{{ t('smsVerify.historyHint') }}</span>
          </div>

          <div
            v-if="allOrdersForMobile.length === 0"
            class="rounded-2xl border border-dashed border-border bg-card px-5 py-10 text-center space-y-3"
          >
            <div class="text-sm font-bold text-foreground">{{ t('smsVerify.emptyHistoryTitle') }}</div>
            <p class="text-xs text-muted-foreground">{{ t('smsVerify.emptyHistoryDesc') }}</p>
            <Button size="sm" @click="mobileTab = 'buy'">
              {{ t('smsVerify.goSelectNumber') }}
            </Button>
          </div>

          <div v-else class="space-y-3">
            <div
              v-for="row in allOrdersForMobile"
              :key="row.order_no"
              role="button"
              tabindex="0"
              class="rounded-2xl border bg-card p-4 space-y-3 transition-all active:scale-[0.99] cursor-pointer"
              :class="isSmsOrderLive(row.status) ? 'border-2 border-primary/45 bg-primary/5 shadow-xs' : 'border-border'"
              @click="selectHistoryOrder(row)"
              @keydown.enter="selectHistoryOrder(row)"
            >
              <div class="flex items-center justify-between gap-2">
                <div class="flex min-w-0 items-center gap-2">
                  <SmsServiceIcon
                    :service-name="row.service_name"
                    :service-code="row.service_code"
                    size="sm"
                  />
                  <div class="min-w-0">
                    <div class="flex items-center gap-1.5 text-sm font-bold text-foreground">
                      <span class="truncate">{{ row.service_name }}</span>
                      <span class="text-muted-foreground">·</span>
                      <SmsCountryFlag
                        :country-name="row.country_name"
                        :country-code="row.country_code"
                        size="xs"
                      />
                      <span class="truncate text-xs font-semibold text-muted-foreground">{{ row.country_name }}</span>
                    </div>
                    <div class="font-mono text-[11px] text-muted-foreground">{{ row.order_no }}</div>
                    <TicketServiceAction business="sms" reference-type="sms_order" :reference="row.order_no" />
                  </div>
                </div>
                <span
                  class="shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-bold"
                  :class="statusBadgeClass(row.status)"
                >
                  {{ t(`smsVerify.status.${row.status}`) }}
                </span>
              </div>

              <div class="flex items-center justify-between gap-2 rounded-xl border border-border bg-background/80 px-3 py-2">
                <div class="min-w-0">
                  <div class="text-[11px] text-muted-foreground">{{ t('smsVerify.phoneLabel') }}</div>
                  <div class="truncate font-mono text-sm font-extrabold text-foreground">
                    {{ row.phone_number || '-' }}
                  </div>
                </div>
                <Button
                  v-if="row.phone_number"
                  size="sm"
                  variant="outline"
                  class="h-8 shrink-0 px-2.5 text-xs"
                  @click.stop="copyText(row.phone_number, `hist-phone-${row.order_no}`)"
                >
                  <Check v-if="copiedField === `hist-phone-${row.order_no}`" class="h-3.5 w-3.5 text-emerald-500" />
                  <Copy v-else class="h-3.5 w-3.5" />
                  <span class="ml-1">{{ copiedField === `hist-phone-${row.order_no}` ? t('common.copied') : t('common.copy') }}</span>
                </Button>
              </div>

              <div class="flex items-center justify-between gap-2 border-t border-border/70 pt-2.5 text-xs">
                <template v-if="row.sms_code">
                  <div class="flex items-center gap-2 min-w-0">
                    <span class="text-muted-foreground">{{ t('smsVerify.codeLabel') }}:</span>
                    <span class="font-mono text-base font-extrabold text-emerald-600 dark:text-emerald-400">
                      {{ row.sms_code }}
                    </span>
                  </div>
                  <Button
                    size="sm"
                    variant="default"
                    class="h-8 shrink-0 px-2.5 text-xs"
                    @click.stop="copyText(row.sms_code, `hist-code-${row.order_no}`)"
                  >
                    <Check v-if="copiedField === `hist-code-${row.order_no}`" class="h-3.5 w-3.5" />
                    <Copy v-else class="h-3.5 w-3.5" />
                    <span class="ml-1">{{ copiedField === `hist-code-${row.order_no}` ? t('common.copied') : t('common.copy') }}</span>
                  </Button>
                </template>
                <template v-else-if="isSmsOrderLive(row.status)">
                  <span class="font-semibold text-primary">
                    {{ t('smsVerify.miniBarWaiting', { time: formatCountdown(computeRemainingSeconds(row.expires_at, nowMs)) }) }}
                  </span>
                  <span class="inline-flex items-center gap-1 rounded-lg bg-primary px-2.5 py-1 font-bold text-primary-foreground">
                    <span>{{ t('smsVerify.miniBarView') }}</span>
                    <ArrowUpRight class="h-3.5 w-3.5" />
                  </span>
                </template>
                <template v-else>
                  <div class="flex flex-wrap items-center gap-1.5 font-mono text-muted-foreground">
                    <span>{{ formatPrice(row.sale_amount, row.currency) }}</span>
                    <span
                      v-if="hasPositiveMoneyValue(row.coupon_discount)"
                      class="rounded bg-emerald-500/12 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-600 dark:text-emerald-400"
                    >
                      {{ t('smsVerify.couponBadgeShort', { amount: formatPrice(row.coupon_discount, row.currency) }) }}
                    </span>
                  </div>
                  <span class="font-medium text-primary">{{ t('smsVerify.tapToViewDetail') }} →</span>
                </template>
              </div>
            </div>
          </div>
        </section>

        <!-- 3-Step Flow (hidden on mobile when My Numbers tab is active) -->
        <div
          v-if="!disabled"
          class="grid-cols-1 items-start gap-5 lg:grid lg:grid-cols-12 lg:gap-6"
          :class="mobileTab === 'orders' && userAuthStore.isAuthenticated ? 'hidden lg:grid' : 'grid'"
        >
          <!-- Step 1: Select Service -->
          <section class="rounded-2xl border border-border bg-card p-4 sm:p-5 space-y-3.5 sm:space-y-4 lg:col-span-4">
            <div class="flex items-center gap-2 border-b border-border pb-3">
              <span class="inline-flex h-6 w-6 items-center justify-center rounded-full bg-primary text-xs font-extrabold text-primary-foreground">1</span>
              <h2 class="text-sm font-bold text-foreground">{{ t('smsVerify.step1Title') }}</h2>
            </div>
            <Input v-model="serviceSearch" :placeholder="t('smsVerify.searchService')" />
            <div v-if="loading" class="space-y-2">
              <div v-for="i in 5" :key="i" class="h-12 rounded-xl bg-secondary/60 animate-pulse" />
            </div>
            <div v-else-if="filteredServices.length === 0" class="py-8 text-center text-xs text-muted-foreground">
              {{ t('smsVerify.noServices') }}
            </div>
            <div v-else class="max-h-[260px] lg:max-h-[440px] space-y-2 overflow-y-auto pr-1">
              <button
                v-for="svc in filteredServices"
                :key="svc.service_code"
                type="button"
                class="flex w-full items-center justify-between rounded-xl border p-3 text-left transition-all"
                :class="selectedService?.service_code === svc.service_code ? 'border-primary bg-primary/8 ring-1 ring-primary/30' : 'border-border hover:border-primary/40'"
                @click="selectService(svc)"
              >
                <div class="flex min-w-0 items-center gap-3">
                  <SmsServiceIcon
                    :service-name="svc.service_name"
                    :service-code="svc.service_code"
                    :featured-key="svc.featured_key"
                    size="md"
                  />
                  <div class="min-w-0">
                    <div class="truncate text-sm font-semibold text-foreground">{{ svc.service_name }}</div>
                    <div class="text-[11px] text-muted-foreground">{{ t('smsVerify.stockCount', { count: svc.total_stock }) }}</div>
                  </div>
                </div>
                <div class="shrink-0 text-right font-mono">
                  <div class="text-xs font-bold text-primary">{{ formatPrice(svc.min_price, svc.currency) }}+</div>
                </div>
              </button>
            </div>
          </section>

          <!-- Step 2: Select Country -->
          <section class="rounded-2xl border border-border bg-card p-4 sm:p-5 space-y-3.5 sm:space-y-4 lg:col-span-4">
            <div class="flex items-center gap-2 border-b border-border pb-3">
              <span class="inline-flex h-6 w-6 items-center justify-center rounded-full bg-primary text-xs font-extrabold text-primary-foreground">2</span>
              <h2 class="text-sm font-bold text-foreground">{{ t('smsVerify.step2Title') }}</h2>
            </div>
            <Input v-model="countrySearch" :placeholder="t('smsVerify.searchCountry')" :disabled="!selectedService" />
            <div v-if="!selectedService" class="py-10 text-center text-xs text-muted-foreground">
              {{ t('smsVerify.selectServiceFirst') }}
            </div>
            <div v-else-if="countriesLoading" class="space-y-2">
              <div v-for="i in 4" :key="i" class="h-12 rounded-xl bg-secondary/60 animate-pulse" />
            </div>
            <div v-else-if="filteredCountries.length === 0" class="py-8 text-center text-xs text-muted-foreground">
              {{ t('smsVerify.noCountries') }}
            </div>
            <div v-else class="max-h-[260px] lg:max-h-[440px] space-y-2 overflow-y-auto pr-1">
              <button
                v-for="country in filteredCountries"
                :key="country.country_code"
                type="button"
                class="flex w-full items-center justify-between rounded-xl border p-3 text-left transition-all"
                :class="selectedCountry?.country_code === country.country_code ? 'border-primary bg-primary/8 ring-1 ring-primary/30' : 'border-border hover:border-primary/40'"
                @click="countryCode = country.country_code"
              >
                <div class="flex min-w-0 items-center gap-3">
                  <SmsCountryFlag
                    :country-name="country.country_name"
                    :country-code="country.country_code"
                    size="md"
                  />
                  <div class="min-w-0">
                    <div class="truncate text-sm font-semibold text-foreground">{{ country.country_name }}</div>
                    <div class="text-[11px] text-muted-foreground">{{ t('smsVerify.stockCount', { count: country.stock }) }}</div>
                  </div>
                </div>
                <div class="shrink-0 font-mono text-sm font-bold text-primary">
                  {{ formatPrice(country.sale_amount, country.currency) }}
                </div>
              </button>
            </div>
          </section>

          <!-- Step 3: Confirm & Pay -->
          <aside
            class="rounded-2xl border border-border bg-card p-4 sm:p-5 space-y-4 lg:sticky lg:col-span-4 transition-[top] duration-200"
            :class="showDesktopDockedBar ? 'lg:top-[154px]' : 'lg:top-24'"
          >
            <div class="flex items-center gap-2 border-b border-border pb-3">
              <span class="inline-flex h-6 w-6 items-center justify-center rounded-full bg-primary text-xs font-extrabold text-primary-foreground">3</span>
              <h2 class="text-sm font-bold text-foreground">{{ t('smsVerify.step3Title') }}</h2>
            </div>

            <div class="space-y-2.5 text-xs">
              <div class="flex items-center justify-between gap-2">
                <span class="text-muted-foreground">{{ t('smsVerify.summaryService') }}</span>
                <span class="inline-flex min-w-0 items-center gap-1.5 font-semibold text-foreground">
                  <SmsServiceIcon
                    v-if="selectedService"
                    :service-name="selectedService.service_name"
                    :service-code="selectedService.service_code"
                    :featured-key="selectedService.featured_key"
                    size="xs"
                  />
                  <span class="truncate">{{ selectedService?.service_name || '-' }}</span>
                </span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span class="text-muted-foreground">{{ t('smsVerify.summaryCountry') }}</span>
                <span class="inline-flex min-w-0 items-center gap-1.5 font-semibold text-foreground">
                  <SmsCountryFlag
                    v-if="selectedCountry"
                    :country-name="selectedCountry.country_name"
                    :country-code="selectedCountry.country_code"
                    size="xs"
                  />
                  <span class="truncate">{{ selectedCountry?.country_name || '-' }}</span>
                </span>
              </div>
              <div class="flex justify-between">
                <span class="text-muted-foreground">{{ t('smsVerify.summaryPayMethod') }}</span>
                <span class="font-semibold text-foreground">{{ t('smsVerify.walletBalancePay') }}</span>
              </div>
              <div v-if="userAuthStore.isAuthenticated" class="flex justify-between">
                <span class="text-muted-foreground">{{ t('smsVerify.yourBalance') }}</span>
                <span class="font-mono font-semibold text-foreground">{{ formatPrice(walletBalance, currency) }}</span>
              </div>

              <!-- Coupon Input & Quick Personal Vouchers -->
              <div
                v-if="userAuthStore.isAuthenticated"
                class="space-y-2 rounded-xl border border-border/80 bg-secondary/35 p-3"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="inline-flex items-center gap-1.5 font-semibold text-foreground">
                    <Ticket class="h-3.5 w-3.5 text-primary" />
                    <span>{{ t('smsVerify.couponLabel') }}</span>
                  </span>
                  <div v-if="payableSummary?.hasDiscount" class="flex items-center gap-2">
                    <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 font-mono text-[11px] font-bold text-emerald-600 dark:text-emerald-400">
                      {{ t('smsVerify.couponApplied', { amount: formatPrice(payableSummary.discountAmount, payableSummary.currency) }) }}
                    </span>
                    <button
                      type="button"
                      class="text-[11px] font-medium text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
                      @click="clearCoupon"
                    >
                      {{ t('smsVerify.couponRemove') }}
                    </button>
                  </div>
                </div>

                <div class="flex items-center gap-1.5">
                  <Input
                    v-model="couponInput"
                    class="h-8 bg-card font-mono text-xs"
                    :placeholder="t('smsVerify.couponPlaceholder')"
                    :disabled="!selectedCountry || couponApplying"
                    @keyup.enter="applyCoupon()"
                  />
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    class="h-8 shrink-0 px-3 text-xs font-semibold"
                    :disabled="!selectedCountry || !couponInput.trim() || couponApplying"
                    @click="applyCoupon()"
                  >
                    {{ couponApplying ? t('common.loading') : t('smsVerify.couponApply') }}
                  </Button>
                </div>

                <div v-if="couponError" class="text-[11px] leading-snug text-destructive">
                  {{ couponError }}
                </div>

                <div v-if="myCoupons.length > 0" class="space-y-1.5 pt-0.5">
                  <div class="text-[11px] font-medium text-muted-foreground">{{ t('smsVerify.couponMyAvailable') }}</div>
                  <div class="flex flex-wrap gap-1.5">
                    <button
                      v-for="item in myCoupons"
                      :key="item.id"
                      type="button"
                      class="inline-flex items-center gap-1 rounded-lg border px-2 py-1 text-[11px] font-medium transition-colors"
                      :class="
                        appliedCouponCode === item.code
                          ? 'border-emerald-500/60 bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
                          : 'border-border bg-card text-foreground hover:border-primary/50 hover:bg-primary/5'
                      "
                      :disabled="!selectedCountry || couponApplying"
                      @click="toggleQuickCoupon(item.code)"
                    >
                      <span class="font-mono font-semibold">{{ item.code }}</span>
                      <span class="text-muted-foreground">·</span>
                      <span>
                        {{
                          item.type === 'percent'
                            ? t('smsVerify.couponPercentShort', { percent: item.value })
                            : t('smsVerify.couponFixedShort', { amount: formatPrice(item.value, currency) })
                        }}
                      </span>
                    </button>
                  </div>
                </div>
              </div>

              <template v-if="payableSummary?.hasDiscount">
                <div class="flex justify-between">
                  <span class="text-muted-foreground">{{ t('smsVerify.originalAmount') }}</span>
                  <span class="font-mono text-muted-foreground line-through">
                    {{ formatPrice(payableSummary.originalAmount, payableSummary.currency) }}
                  </span>
                </div>
                <div class="flex justify-between">
                  <span class="text-muted-foreground">
                    {{ t('smsVerify.couponDiscount') }}
                    <span v-if="payableSummary.appliedCode" class="font-mono">({{ payableSummary.appliedCode }})</span>
                  </span>
                  <span class="font-mono font-semibold text-emerald-600 dark:text-emerald-400">
                    -{{ formatPrice(payableSummary.discountAmount, payableSummary.currency) }}
                  </span>
                </div>
              </template>

              <div class="flex items-baseline justify-between border-t border-border pt-3">
                <span class="text-sm font-bold text-foreground">{{ t('smsVerify.totalPayable') }}</span>
                <span class="font-mono text-2xl font-extrabold text-primary">
                  {{ payableSummary ? formatPrice(payableSummary.payAmount, payableSummary.currency) : '-' }}
                </span>
              </div>
            </div>

            <div v-if="actionError" class="rounded-xl border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {{ actionError }}
            </div>

            <template v-if="!userAuthStore.isAuthenticated">
              <Button as-child class="w-full">
                <RouterLink :to="loginTarget">{{ t('smsVerify.loginToPurchase') }}</RouterLink>
              </Button>
            </template>
            <template v-else>
              <Button
                class="w-full"
                :disabled="!selectedService || !selectedCountry || submitting || couponApplying"
                @click="handleAcquireNumber"
              >
                {{
                  submitting
                    ? t('common.loading')
                    : (payableSummary?.isZeroPayable ? t('smsVerify.couponFreeAcquire') : t('smsVerify.acquireButton'))
                }}
              </Button>
            </template>

            <p class="text-[11px] leading-relaxed text-muted-foreground">
              {{ t('smsVerify.policyFootnote') }}
            </p>
          </aside>
        </div>

        <!-- Desktop Recent History Table -->
        <section
          v-if="userAuthStore.isAuthenticated && history.length > 0"
          class="hidden lg:block rounded-2xl border border-border bg-card p-6 space-y-4"
        >
          <div class="flex items-center justify-between gap-2">
            <h2 class="text-base font-bold text-foreground">{{ t('smsVerify.historyTitle') }}</h2>
            <span class="text-xs text-muted-foreground">{{ t('smsVerify.historyHint') }}</span>
          </div>
          <div class="overflow-x-auto">
            <table class="w-full min-w-[600px] border-collapse text-left text-xs">
              <thead>
                <tr class="border-b border-border text-muted-foreground">
                  <th class="py-2 pr-3 font-semibold">{{ t('smsVerify.colOrderNo') }}</th>
                  <th class="py-2 px-3 font-semibold">{{ t('smsVerify.summaryService') }}</th>
                  <th class="py-2 px-3 font-semibold">{{ t('smsVerify.phoneLabel') }}</th>
                  <th class="py-2 px-3 font-semibold">{{ t('smsVerify.codeLabel') }}</th>
                  <th class="py-2 px-3 font-semibold">{{ t('smsVerify.colAmount') }}</th>
                  <th class="py-2 pl-3 font-semibold text-right">{{ t('smsVerify.colStatus') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-border">
                <tr
                  v-for="row in history"
                  :key="row.order_no"
                  class="cursor-pointer hover:bg-secondary/35"
                  :class="activeOrder?.order_no === row.order_no ? 'bg-primary/5' : ''"
                  @click="selectHistoryOrder(row)"
                >
                  <td class="py-2.5 pr-3">
                    <div class="font-mono">{{ row.order_no }}</div>
                    <TicketServiceAction business="sms" reference-type="sms_order" :reference="row.order_no" />
                  </td>
                  <td class="py-2.5 px-3">
                    <div class="flex items-center gap-1.5">
                      <SmsServiceIcon
                        :service-name="row.service_name"
                        :service-code="row.service_code"
                        size="xs"
                      />
                      <span>{{ row.service_name }}</span>
                      <span class="text-muted-foreground">·</span>
                      <SmsCountryFlag
                        :country-name="row.country_name"
                        :country-code="row.country_code"
                        size="xs"
                      />
                      <span>{{ row.country_name }}</span>
                    </div>
                  </td>
                  <td class="py-2.5 px-3 font-mono">{{ row.phone_number || '-' }}</td>
                  <td class="py-2.5 px-3 font-mono font-bold text-emerald-600 dark:text-emerald-400">{{ row.sms_code || '-' }}</td>
                  <td class="py-2.5 px-3 font-mono">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span>{{ formatPrice(row.sale_amount, row.currency) }}</span>
                      <span
                        v-if="hasPositiveMoneyValue(row.coupon_discount)"
                        class="rounded bg-emerald-500/12 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-600 dark:text-emerald-400"
                      >
                        {{ t('smsVerify.couponBadgeShort', { amount: formatPrice(row.coupon_discount, row.currency) }) }}
                      </span>
                    </div>
                  </td>
                  <td class="py-2.5 pl-3 text-right">
                    <span class="rounded-full px-2 py-0.5 text-[11px] font-semibold" :class="statusBadgeClass(row.status)">
                      {{ t(`smsVerify.status.${row.status}`) }}
                    </span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </template>
    </div>

    <!-- Desktop Scroll-Compact Docked Live Bar (slides in below navbar when top card scrolls out) -->
    <Transition
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="-translate-y-3 opacity-0"
      enter-to-class="translate-y-0 opacity-100"
      leave-active-class="transition duration-150 ease-in"
      leave-from-class="translate-y-0 opacity-100"
      leave-to-class="-translate-y-3 opacity-0"
    >
      <div
        v-if="!loading && !disabled && showDesktopDockedBar && activeOrder"
        class="hidden lg:block fixed left-1/2 top-[78px] z-30 w-[min(1240px,calc(100%-3rem))] -translate-x-1/2"
      >
        <div
          class="flex items-center justify-between gap-4 rounded-2xl border-2 bg-card/95 px-4 py-2.5 shadow-xl backdrop-blur-md"
          :class="activeOrder.status === 'received' ? 'border-emerald-500/50' : 'border-primary/45'"
        >
          <!-- Left: Service + Country + Phone + Copy -->
          <div class="flex min-w-0 items-center gap-3">
            <div class="relative shrink-0">
              <span
                v-if="isActiveOrderLive"
                class="absolute -inset-1 rounded-xl bg-primary/25 animate-ping"
              />
              <SmsServiceIcon
                class="relative"
                :service-name="activeOrder.service_name"
                :service-code="activeOrder.service_code"
                size="sm"
              />
            </div>

            <div class="flex min-w-0 items-center gap-2">
              <SmsCountryFlag
                :country-name="activeOrder.country_name"
                :country-code="activeOrder.country_code"
                size="xs"
              />
              <span class="truncate font-mono text-sm font-extrabold text-foreground select-all">
                {{ activeOrder.phone_number || '-' }}
              </span>
              <Button
                v-if="activeOrder.phone_number"
                size="sm"
                variant="outline"
                class="h-7 shrink-0 px-2.5 text-xs"
                @click="copyText(activeOrder.phone_number, 'phone')"
              >
                <Check v-if="copiedField === 'phone'" class="h-3.5 w-3.5 text-emerald-500" />
                <Copy v-else class="h-3.5 w-3.5" />
                <span class="ml-1">{{ copiedField === 'phone' ? t('common.copied') : t('common.copy') }}</span>
              </Button>
            </div>
          </div>

          <div class="h-6 w-px shrink-0 bg-border" />

          <!-- Center: Live SMS Code + Copy -->
          <div class="flex min-w-0 flex-1 items-center justify-center gap-2.5">
            <span class="shrink-0 text-xs font-medium text-muted-foreground">{{ t('smsVerify.codeLabel') }}</span>
            <template v-if="activeOrder.sms_code">
              <span class="font-mono text-lg font-extrabold tracking-wider text-emerald-600 dark:text-emerald-400 select-all">
                {{ activeOrder.sms_code }}
              </span>
              <Button
                size="sm"
                class="h-7 shrink-0 bg-emerald-600 px-2.5 text-xs text-white hover:bg-emerald-700"
                @click="copyText(activeOrder.sms_code, 'code')"
              >
                <Check v-if="copiedField === 'code'" class="h-3.5 w-3.5" />
                <Copy v-else class="h-3.5 w-3.5" />
                <span class="ml-1">{{ copiedField === 'code' ? t('common.copied') : t('common.copy') }}</span>
              </Button>
            </template>
            <span v-else class="inline-flex items-center gap-1.5 truncate text-xs font-semibold text-primary">
              <span class="h-2 w-2 shrink-0 rounded-full bg-primary animate-pulse" />
              <span class="truncate">{{ t(`smsVerify.status.${activeOrder.status}`) }}</span>
            </span>
          </div>

          <div class="h-6 w-px shrink-0 bg-border" />

          <!-- Right: Countdown + Refresh + Expand + Dismiss -->
          <div class="flex shrink-0 items-center gap-2">
            <span
              v-if="isActiveOrderLive"
              class="rounded-full bg-primary/12 px-2.5 py-1 font-mono text-xs font-bold text-primary"
            >
              {{ formatCountdown(expiresRemainingSec) }}
            </span>

            <Button
              v-if="isActiveOrderLive"
              size="sm"
              variant="outline"
              class="h-7 px-2.5 text-xs"
              :disabled="refreshingOrder"
              @click="refreshActiveOrder"
            >
              <RefreshCw class="h-3.5 w-3.5 mr-1" :class="refreshingOrder ? 'animate-spin' : ''" />
              <span>{{ t('smsVerify.refreshStatus') }}</span>
            </Button>

            <Button
              size="sm"
              variant="secondary"
              class="h-7 px-2.5 text-xs font-semibold"
              @click="focusDesktopActiveCard"
            >
              <ChevronUp class="h-3.5 w-3.5 mr-1" />
              <span>{{ t('smsVerify.desktopDockExpand') }}</span>
            </Button>

            <button
              v-if="activeOrder.status === 'received'"
              type="button"
              class="rounded-lg p-1 text-muted-foreground hover:bg-secondary hover:text-foreground"
              :aria-label="t('smsVerify.sheetCollapse')"
              @click="dismissCompletedMiniBar"
            >
              <X class="h-4 w-4" />
            </button>
          </div>
        </div>
      </div>
    </Transition>

    <!-- Mobile Sticky Bottom Single Slot (Option A: strictly one bar at a time — live order OR quick checkout) -->
    <div
      v-if="!loading && !disabled && mobileBottomBarMode !== 'none'"
      class="fixed inset-x-0 bottom-0 z-[46] pointer-events-none pl-3 pr-16 sm:px-4 pb-[calc(env(safe-area-inset-bottom,0px)+10px)] pt-3 bg-gradient-to-t from-background via-background/95 to-transparent space-y-2 lg:hidden"
    >
      <!-- Inline Mobile Error Banner (e.g., insufficient balance when paying from sticky bar) -->
      <div
        v-if="actionError && mobileBottomBarMode === 'checkout'"
        class="pointer-events-auto flex items-center justify-between gap-2 rounded-xl border border-destructive/35 bg-card px-3 py-2 text-xs text-destructive shadow-md"
      >
        <span class="leading-snug">{{ actionError }}</span>
        <button
          type="button"
          class="shrink-0 rounded-md p-1 text-destructive/80 hover:bg-destructive/10"
          @click="actionError = ''"
        >
          <X class="h-3.5 w-3.5" />
        </button>
      </div>

      <!-- Slot Mode 1: Persistent Minimized Live Bar -->
      <div
        v-if="mobileBottomBarMode === 'live' && activeOrder"
        class="pointer-events-auto flex w-full items-center justify-between gap-2 rounded-2xl border-2 bg-card px-3.5 py-2.5 shadow-xl"
        :class="activeOrder.status === 'received' ? 'border-emerald-500/60' : 'border-primary/60'"
      >
        <button
          type="button"
          class="flex min-w-0 flex-1 items-center justify-between gap-2.5 text-left transition-transform active:scale-[0.99]"
          @click="openMobileSheet"
        >
          <div class="flex min-w-0 items-center gap-2.5">
            <div class="relative shrink-0">
              <span
                v-if="isActiveOrderLive"
                class="absolute -inset-1 rounded-xl bg-primary/25 animate-ping"
              />
              <SmsServiceIcon
                class="relative"
                :service-name="activeOrder.service_name"
                :service-code="activeOrder.service_code"
                size="sm"
              />
            </div>
            <div class="min-w-0">
              <div class="flex items-center gap-1.5 text-xs font-bold text-foreground">
                <SmsCountryFlag
                  :country-name="activeOrder.country_name"
                  :country-code="activeOrder.country_code"
                  size="xs"
                />
                <span class="truncate font-mono">{{ activeOrder.phone_number || activeOrder.service_name }}</span>
              </div>
              <div
                class="truncate font-mono text-xs font-semibold"
                :class="activeOrder.status === 'received' ? 'text-emerald-600 dark:text-emerald-400' : 'text-primary'"
              >
                {{
                  activeOrder.status === 'received'
                    ? t('smsVerify.miniBarReceived', { code: activeOrder.sms_code || '-' })
                    : t('smsVerify.miniBarWaiting', { time: formatCountdown(expiresRemainingSec) })
                }}
              </div>
            </div>
          </div>
          <span
            class="shrink-0 rounded-xl px-3 py-1.5 text-xs font-bold shadow-xs"
            :class="activeOrder.status === 'received' ? 'bg-emerald-600 text-white' : 'bg-primary text-primary-foreground'"
          >
            {{ activeOrder.status === 'received' ? t('smsVerify.miniBarViewCopy') : t('smsVerify.miniBarView') }}
          </span>
        </button>

        <button
          v-if="activeOrder.status === 'received'"
          type="button"
          class="shrink-0 rounded-lg p-1.5 text-muted-foreground hover:bg-secondary hover:text-foreground"
          :aria-label="t('smsVerify.sheetCollapse')"
          @click="dismissCompletedMiniBar"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <!-- Slot Mode 2: Sticky Quick Checkout Bar -->
      <div
        v-else-if="mobileBottomBarMode === 'checkout'"
        class="pointer-events-auto flex items-center justify-between gap-3 rounded-2xl border border-border bg-card/95 px-3.5 py-2.5 shadow-xl backdrop-blur-md"
      >
        <div class="min-w-0">
          <div class="flex items-center gap-1.5 truncate text-xs text-muted-foreground">
            <template v-if="selectedService && selectedCountry">
              <SmsCountryFlag
                :country-name="selectedCountry.country_name"
                :country-code="selectedCountry.country_code"
                size="xs"
              />
              <span class="truncate">{{ selectedService.service_name }} · {{ selectedCountry.country_name }}</span>
            </template>
            <span v-else>{{ t('smsVerify.selectServiceAndCountry') }}</span>
          </div>
          <div class="mt-0.5 flex items-baseline gap-1.5 font-mono leading-none">
            <span class="text-lg font-extrabold text-primary">
              {{ payableSummary ? formatPrice(payableSummary.payAmount, payableSummary.currency) : '-' }}
            </span>
            <span
              v-if="payableSummary?.hasDiscount"
              class="text-[11px] text-muted-foreground line-through"
            >
              {{ formatPrice(payableSummary.originalAmount, payableSummary.currency) }}
            </span>
            <span
              v-if="payableSummary?.hasDiscount"
              class="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-bold text-emerald-600 dark:text-emerald-400"
            >
              -{{ formatPrice(payableSummary.discountAmount, payableSummary.currency) }}
            </span>
          </div>
        </div>

        <Button
          v-if="!userAuthStore.isAuthenticated"
          as-child
          size="sm"
          class="h-10 shrink-0 rounded-xl px-4 text-xs font-bold"
        >
          <RouterLink :to="loginTarget">{{ t('smsVerify.loginToPurchase') }}</RouterLink>
        </Button>
        <Button
          v-else
          size="sm"
          class="h-10 shrink-0 rounded-xl px-4 text-xs font-bold"
          :disabled="!selectedService || !selectedCountry || submitting || couponApplying"
          @click="handleAcquireNumber"
        >
          {{
            submitting
              ? t('common.loading')
              : (payableSummary?.isZeroPayable ? t('smsVerify.mobileFreeAcquireShort') : t('smsVerify.mobileAcquireShort'))
          }}
        </Button>
      </div>
    </div>

    <!-- Mobile Post-Payment Full-Focus Bottom Sheet (Teleports above header/nav/chat widgets) -->
    <Teleport to="body">
      <Transition
        enter-active-class="transition duration-200 ease-out"
        enter-from-class="opacity-0"
        enter-to-class="opacity-100"
        leave-active-class="transition duration-150 ease-in"
        leave-from-class="opacity-100"
        leave-to-class="opacity-0"
      >
        <div
          v-if="mobileSheetOpen && activeOrder"
          class="fixed inset-0 z-[10002] flex flex-col justify-end lg:hidden"
          role="dialog"
          aria-modal="true"
        >
          <!-- Backdrop -->
          <div
            class="absolute inset-0 bg-black/50 backdrop-blur-[2px]"
            @click="minimizeMobileSheet"
          />

          <!-- Sheet Panel -->
          <div class="relative z-10 max-h-[90dvh] overflow-y-auto rounded-t-3xl border-t border-border bg-card px-4 pt-3 pb-[calc(env(safe-area-inset-bottom,0px)+20px)] shadow-2xl space-y-3.5">
            <!-- Handle + Header -->
            <div class="space-y-2.5">
              <div class="mx-auto h-1 w-10 rounded-full bg-border" />
              <div class="flex items-center justify-between gap-2">
                <div class="flex min-w-0 items-center gap-2">
                  <span
                    class="inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-bold"
                    :class="statusBadgeClass(activeOrder.status)"
                  >
                    <span
                      v-if="isActiveOrderLive"
                      class="h-2 w-2 rounded-full bg-current animate-pulse"
                    />
                    <span>{{ t(`smsVerify.status.${activeOrder.status}`) }}</span>
                  </span>
                  <span class="truncate font-mono text-xs text-muted-foreground">{{ activeOrder.order_no }}</span>
                </div>
                <TicketServiceAction business="sms" reference-type="sms_order" :reference="activeOrder.order_no" />
                <button
                  type="button"
                  class="inline-flex shrink-0 items-center gap-1 rounded-xl border border-border bg-secondary px-2.5 py-1.5 text-xs font-semibold text-foreground active:scale-95"
                  @click="minimizeMobileSheet"
                >
                  <span>{{ t('smsVerify.sheetCollapse') }}</span>
                  <ChevronDown class="h-3.5 w-3.5" />
                </button>
              </div>
            </div>

            <!-- Payment / Status Confirmation Banner -->
            <div
              class="flex items-center justify-between gap-2 rounded-xl border px-3 py-2 text-xs"
              :class="
                activeOrder.status === 'received' || isActiveOrderLive
                  ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                  : 'border-border bg-secondary text-muted-foreground'
              "
            >
              <span class="font-semibold leading-snug">
                <template v-if="isActiveOrderLive">
                  ✓ {{ t('smsVerify.sheetPaidReady', { amount: formatPrice(activeOrder.sale_amount, activeOrder.currency) }) }}
                </template>
                <template v-else-if="activeOrder.status === 'received'">
                  ✓ {{ t('smsVerify.sheetCodeReadyBanner') }}
                </template>
                <template v-else>
                  {{ t('smsVerify.sheetRefundedBanner') }}
                </template>
              </span>
              <span
                v-if="isActiveOrderLive"
                class="shrink-0 font-mono text-xs font-extrabold text-foreground"
              >
                {{ formatCountdown(expiresRemainingSec) }}
              </span>
            </div>

            <!-- Step ①: Phone Number Card -->
            <div class="rounded-2xl border border-border bg-background p-3.5 space-y-2.5">
              <div class="flex items-center justify-between gap-2 text-xs">
                <span class="font-semibold text-muted-foreground">{{ t('smsVerify.stepPhoneTitle') }}</span>
                <span class="inline-flex min-w-0 items-center gap-1.5 font-semibold text-foreground">
                  <SmsServiceIcon
                    :service-name="activeOrder.service_name"
                    :service-code="activeOrder.service_code"
                    size="xs"
                  />
                  <span class="truncate">{{ activeOrder.service_name }}</span>
                  <span class="text-muted-foreground">·</span>
                  <SmsCountryFlag
                    :country-name="activeOrder.country_name"
                    :country-code="activeOrder.country_code"
                    size="xs"
                  />
                  <span class="truncate">{{ activeOrder.country_name }}</span>
                </span>
              </div>

              <div class="font-mono text-2xl font-extrabold tracking-tight text-foreground select-all break-all">
                {{ activeOrder.phone_number || '-' }}
              </div>

              <Button
                v-if="activeOrder.phone_number"
                variant="outline"
                class="h-11 w-full rounded-xl text-xs font-bold"
                :class="copiedField === 'phone' ? 'border-emerald-500/50 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300' : ''"
                @click="copyText(activeOrder.phone_number, 'phone')"
              >
                <Check v-if="copiedField === 'phone'" class="mr-1.5 h-4 w-4 text-emerald-500" />
                <Copy v-else class="mr-1.5 h-4 w-4" />
                <span>{{ copiedField === 'phone' ? t('smsVerify.copiedPhoneHint') : t('smsVerify.copyPhoneAction') }}</span>
              </Button>
            </div>

            <!-- Step ②: Live SMS Code Panel -->
            <div
              class="rounded-2xl border-2 p-3.5 space-y-3"
              :class="
                activeOrder.sms_code
                  ? 'border-emerald-500/45 bg-emerald-500/8'
                  : (isActiveOrderLive ? 'border-primary/40 bg-primary/8' : 'border-border bg-secondary/40')
              "
            >
              <div class="flex items-center justify-between gap-2 text-xs">
                <span class="font-bold text-foreground">{{ t('smsVerify.stepCodeTitle') }}</span>
                <span v-if="isActiveOrderLive" class="font-mono font-semibold text-primary">
                  {{ t('smsVerify.autoPollHint') }}
                </span>
              </div>

              <!-- Received Code View -->
              <template v-if="activeOrder.sms_code">
                <div class="rounded-xl border border-emerald-500/30 bg-card px-4 py-3 text-center">
                  <div class="font-mono text-3xl font-extrabold tracking-[0.18em] text-emerald-600 dark:text-emerald-400 select-all">
                    {{ activeOrder.sms_code }}
                  </div>
                </div>
                <Button
                  class="h-11 w-full rounded-xl bg-emerald-600 text-xs font-bold text-white hover:bg-emerald-700"
                  @click="copyText(activeOrder.sms_code, 'code')"
                >
                  <Check v-if="copiedField === 'code'" class="mr-1.5 h-4 w-4" />
                  <Copy v-else class="mr-1.5 h-4 w-4" />
                  <span>{{ copiedField === 'code' ? t('common.copied') : `${t('smsVerify.copyCodeAction')} ${activeOrder.sms_code}` }}</span>
                </Button>
              </template>

              <!-- Waiting View -->
              <template v-else-if="isActiveOrderLive">
                <div class="flex items-center gap-3">
                  <div class="relative flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-primary/15 text-primary">
                    <span class="absolute inset-0 rounded-full bg-primary/25 animate-ping" />
                    <MessageSquare class="relative h-4 w-4" />
                  </div>
                  <div class="min-w-0">
                    <div class="text-sm font-bold text-foreground">{{ t('smsVerify.waitingCodeTitle') }}</div>
                    <div class="text-xs leading-relaxed text-muted-foreground">{{ t('smsVerify.waitingCodeGuide') }}</div>
                  </div>
                </div>

                <div class="space-y-1.5">
                  <div class="h-1.5 w-full overflow-hidden rounded-full bg-card">
                    <div
                      class="h-full rounded-full bg-primary transition-all duration-500"
                      :style="{ width: `${expiryProgressPercent}%` }"
                    />
                  </div>
                  <div class="flex items-center justify-between font-mono text-xs text-muted-foreground">
                    <span>{{ t('smsVerify.expiresIn', { time: formatCountdown(expiresRemainingSec) }) }}</span>
                    <span v-if="cancelRemainingSec > 0">{{ t('smsVerify.cancelLockedShort', { time: formatCountdown(cancelRemainingSec) }) }}</span>
                  </div>
                </div>
              </template>

              <!-- Closed / Refunded View -->
              <template v-else>
                <div class="py-2 text-center text-xs text-muted-foreground">
                  {{ t(`smsVerify.status.${activeOrder.status}`) }}
                </div>
              </template>
            </div>

            <!-- Inline Error Inside Sheet -->
            <div v-if="actionError" class="rounded-xl border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {{ actionError }}
            </div>

            <!-- Sheet Footer Actions -->
            <div v-if="isActiveOrderLive" class="grid grid-cols-2 gap-2.5 pt-0.5">
              <Button
                variant="outline"
                class="h-10 rounded-xl text-xs font-semibold"
                :disabled="refreshingOrder"
                @click="refreshActiveOrder"
              >
                <RefreshCw class="mr-1.5 h-3.5 w-3.5" :class="refreshingOrder ? 'animate-spin' : ''" />
                <span>{{ t('smsVerify.refreshStatus') }}</span>
              </Button>
              <Button
                variant="destructive"
                class="h-10 rounded-xl text-xs font-semibold"
                :disabled="cancelRemainingSec > 0 || cancelling"
                @click="handleCancelOrder"
              >
                <template v-if="cancelling">{{ t('common.loading') }}</template>
                <template v-else-if="cancelRemainingSec > 0">{{ t('smsVerify.cancelLockedShort', { time: formatCountdown(cancelRemainingSec) }) }}</template>
                <template v-else>{{ t('smsVerify.cancelAndRefund') }}</template>
              </Button>
            </div>

            <div v-else class="grid grid-cols-2 gap-2.5 pt-0.5">
              <Button
                variant="outline"
                class="h-10 rounded-xl text-xs font-semibold"
                @click="openMobileOrdersTab"
              >
                {{ t('smsVerify.viewAllHistory') }}
              </Button>
              <Button
                class="h-10 rounded-xl text-xs font-bold"
                @click="startNewAcquisition"
              >
                {{ t('smsVerify.getAnotherNumber') }}
              </Button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import TicketServiceAction from '@/components/ticket/TicketServiceAction.vue'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  ArrowUpRight,
  Check,
  ChevronDown,
  ChevronUp,
  Copy,
  ListOrdered,
  MessageSquare,
  Phone,
  RefreshCw,
  ShieldCheck,
  Ticket,
  X,
} from 'lucide-vue-next'
import { enterpriseAPI, smsVerifyAPI, walletAPI } from '../api'
import type { UserPersonalCouponData } from '../api'
import { useUserAuthStore } from '../stores/userAuth'
import { useAppStore } from '../stores/app'
import { useLocalized } from '../composables/useProduct'
import { queryChoice, queryString, usePageState } from '../composables/usePageQuery'
import {
  computeExpiryProgressPercent,
  computeRemainingSeconds,
  countLiveSmsOrders,
  findActiveWaitingOrder,
  formatSmsCountdown,
  hasPositiveMoneyValue,
  isSmsOrderLive,
  normalizeSmsCopyValue,
  resolveMobileBottomBarMode,
  resolveSmsPayableSummary,
  shouldAutoOpenMobileSheet,
  shouldShowDesktopDockedBar,
} from '../utils/smsOrderView'
import type { SmsCouponPreviewLike } from '../utils/smsOrderView'
import {
  SMS_CATALOG_AUTO_REFRESH_MS,
  smsCatalogCache,
  type SmsCountryOffer,
  type SmsServiceItem,
} from '../utils/smsCatalogCache'
import EmptyState from '../components/EmptyState.vue'
import SmsServiceIcon from '../components/sms/SmsServiceIcon.vue'
import SmsCountryFlag from '../components/sms/SmsCountryFlag.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

const { t } = useI18n()
const route = useRoute()
const loginTarget = computed(() => ({ path: '/auth/login', query: { redirect: route.fullPath } }))
const appStore = useAppStore()
const userAuthStore = useUserAuthStore()
const { formatPrice, siteCurrency } = useLocalized()

interface SmsOrder {
  order_no: string
  service_code: string
  service_name: string
  country_code: string
  country_name: string
  phone_number: string
  sms_code: string
  original_amount?: string
  coupon_code?: string
  coupon_discount?: string
  sale_amount: string
  currency: string
  status: string
  cancel_after_at: string
  expires_at: string
  created_at: string
}

const loading = ref(true)
const serviceOff = computed(() => appStore.config?.sms_verify_enabled === false)
const catalogUnavailable = ref(false)
const disabled = computed(() => serviceOff.value || catalogUnavailable.value)
const currency = ref(siteCurrency.value || 'CNY')
const services = ref<SmsServiceItem[]>([])
const countries = ref<SmsCountryOffer[]>([])
const countriesLoading = ref(false)
const serviceSearch = ref('')
const countrySearch = ref('')
const serviceCode = ref('')
const countryCode = ref('')
const selectedService = ref<SmsServiceItem | null>(null)
const selectedCountry = computed(() => countries.value.find(item => item.country_code === countryCode.value) ?? null)
const walletBalance = ref('0.00')
const submitting = ref(false)
const cancelling = ref(false)
const refreshingOrder = ref(false)
const actionError = ref('')
const couponInput = ref('')
const appliedCouponCode = ref('')
const couponPreview = ref<SmsCouponPreviewLike | null>(null)
const couponApplying = ref(false)
const couponError = ref('')
const myCoupons = ref<UserPersonalCouponData[]>([])
const activeOrder = ref<SmsOrder | null>(null)
const history = ref<SmsOrder[]>([])
const copiedField = ref('')
const nowMs = ref(Date.now())

// Mobile post-payment workbench state
const mobileTab = ref<'buy' | 'orders'>('buy')
const mobileSheetOpen = ref(false)
const dismissedOrderNo = ref('')
const dismissedReceivedOrderNo = ref('')

// Desktop active order highlight, smooth scroll, and compact docked sticky bar
const activeOrderCardRef = ref<HTMLElement | null>(null)
const activeOrderHighlighted = ref(false)
const desktopCardScrolledPast = ref(false)

let pollTimer: number | null = null
let tickTimer: number | null = null
let catalogRefreshTimer: number | null = null
let highlightTimer: number | null = null
let couponPreviewSeq = 0
let countryRequestSeq = 0

const payableSummary = computed(() =>
  resolveSmsPayableSummary({
    selectedServiceCode: selectedService.value?.service_code,
    selectedCountry: selectedCountry.value,
    couponPreview: couponPreview.value,
    fallbackCurrency: currency.value,
  }),
)

const isMobileViewport = (): boolean => typeof window !== 'undefined' && window.innerWidth < 1024

const filteredServices = computed(() => {
  const q = serviceSearch.value.trim().toLowerCase()
  if (!q) return services.value
  return services.value.filter(
    (s) => s.service_name.toLowerCase().includes(q) || s.service_code.toLowerCase().includes(q),
  )
})

const filteredCountries = computed(() => {
  const q = countrySearch.value.trim().toLowerCase()
  if (!q) return countries.value
  return countries.value.filter(
    (c) => c.country_name.toLowerCase().includes(q) || c.country_code.toLowerCase().includes(q),
  )
})

const isActiveOrderLive = computed(() => isSmsOrderLive(activeOrder.value?.status))

const allOrdersForMobile = computed<SmsOrder[]>(() => {
  const items: SmsOrder[] = []
  const seen = new Set<string>()
  if (activeOrder.value) {
    items.push(activeOrder.value)
    seen.add(activeOrder.value.order_no)
  }
  for (const row of history.value) {
    if (!seen.has(row.order_no)) {
      items.push(row)
      seen.add(row.order_no)
    }
  }
  return items
})

const liveOrderCount = computed(() => countLiveSmsOrders(allOrdersForMobile.value))

const mobileBottomBarMode = computed(() =>
  resolveMobileBottomBarMode({
    order: activeOrder.value,
    sheetOpen: mobileSheetOpen.value,
    mobileTab: mobileTab.value,
    isAuthenticated: userAuthStore.isAuthenticated,
    dismissedReceivedOrderNo: dismissedReceivedOrderNo.value,
  }),
)

const showDesktopDockedBar = computed(() =>
  shouldShowDesktopDockedBar({
    order: activeOrder.value,
    cardScrolledPast: desktopCardScrolledPast.value,
    dismissedReceivedOrderNo: dismissedReceivedOrderNo.value,
  }),
)

const cancelRemainingSec = computed(() => {
  return computeRemainingSeconds(activeOrder.value?.cancel_after_at, nowMs.value)
})

const expiresRemainingSec = computed(() => {
  return computeRemainingSeconds(activeOrder.value?.expires_at, nowMs.value)
})

const expiryProgressPercent = computed(() => {
  return computeExpiryProgressPercent(expiresRemainingSec.value)
})

const formatCountdown = (seconds: number): string => formatSmsCountdown(seconds)

const statusBadgeClass = (status: string) => {
  if (status === 'received') return 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
  if (status === 'waiting_code' || status === 'acquiring') return 'bg-primary/15 text-primary'
  return 'bg-muted text-muted-foreground'
}

const syncOrderIntoHistory = (order: SmsOrder) => {
  const idx = history.value.findIndex((item) => item.order_no === order.order_no)
  if (idx >= 0) {
    history.value[idx] = order
  } else {
    history.value = [order, ...history.value]
  }
}

const focusDesktopActiveCard = async () => {
  await nextTick()
  activeOrderCardRef.value?.scrollIntoView({ behavior: 'smooth', block: 'center' })
  activeOrderHighlighted.value = true
  if (highlightTimer !== null) window.clearTimeout(highlightTimer)
  highlightTimer = window.setTimeout(() => {
    activeOrderHighlighted.value = false
  }, 1600)
}

const presentActiveOrder = async () => {
  if (!activeOrder.value) return
  if (isMobileViewport()) {
    mobileSheetOpen.value = true
  } else {
    await focusDesktopActiveCard()
  }
}

const openMobileSheet = () => {
  if (!activeOrder.value) return
  mobileSheetOpen.value = true
}

const minimizeMobileSheet = () => {
  if (activeOrder.value) {
    dismissedOrderNo.value = activeOrder.value.order_no
  }
  mobileSheetOpen.value = false
}

const dismissCompletedMiniBar = () => {
  if (activeOrder.value && activeOrder.value.status === 'received') {
    dismissedReceivedOrderNo.value = activeOrder.value.order_no
  }
}

const openMobileOrdersTab = () => {
  minimizeMobileSheet()
  mobileTab.value = 'orders'
}

const startNewAcquisition = () => {
  if (activeOrder.value && activeOrder.value.status === 'received') {
    dismissedReceivedOrderNo.value = activeOrder.value.order_no
  }
  minimizeMobileSheet()
  mobileTab.value = 'buy'
}

const selectHistoryOrder = async (row: SmsOrder) => {
  activeOrder.value = row
  actionError.value = ''
  if (row.status === 'received') {
    dismissedReceivedOrderNo.value = row.order_no
  }
  await presentActiveOrder()
}

const copyText = async (val: string, field: string) => {
  const normalized = normalizeSmsCopyValue(val)
  if (!normalized) return
  let copied = false
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(normalized)
      copied = true
    }
  } catch {
    copied = false
  }
  if (!copied && typeof document !== 'undefined') {
    try {
      const textarea = document.createElement('textarea')
      textarea.value = normalized
      textarea.setAttribute('readonly', '')
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      copied = document.execCommand('copy')
      document.body.removeChild(textarea)
    } catch {
      copied = false
    }
  }
  if (copied) {
    copiedField.value = field
    window.setTimeout(() => {
      if (copiedField.value === field) copiedField.value = ''
    }, 1800)
  }
}

const fetchRemoteServices = async () => {
  const res = await smsVerifyAPI.listServices()
  const d = res.data?.data
  return {
    currency: String(d?.currency || siteCurrency.value || 'CNY'),
    synced_at: d?.synced_at ? String(d.synced_at) : null,
    items: Array.isArray(d?.items) ? (d.items as SmsServiceItem[]) : [],
  }
}

const fetchRemoteCountries = async (serviceCode: string) => {
  const res = await smsVerifyAPI.listCountries(serviceCode)
  const d = res.data?.data
  return {
    synced_at: d?.synced_at ? String(d.synced_at) : null,
    items: Array.isArray(d?.items) ? (d.items as SmsCountryOffer[]) : [],
  }
}

const applyServicesSnapshot = (snap: { currency: string; items: SmsServiceItem[] }) => {
  currency.value = snap.currency || siteCurrency.value || 'CNY'
  services.value = snap.items
  catalogUnavailable.value = false
  if (selectedService.value) {
    const updated = snap.items.find((s) => s.service_code === selectedService.value?.service_code)
    if (updated) {
      selectedService.value = updated
    } else {
      selectedService.value = null
      countries.value = []
      countryCode.value = ''
    }
  }
}

const applyCountriesSnapshot = (items: SmsCountryOffer[]) => {
  countries.value = items
  if (!selectedCountry.value) countryCode.value = items[0]?.country_code ?? ''
}

const loadServices = async (options: { force?: boolean; silent?: boolean } = {}) => {
  // A cached catalog must not override the current storefront setting.
  if (serviceOff.value) {
    loading.value = false
    return
  }
  const cached = !options.force ? smsCatalogCache.readServices() : null
  if (cached && !options.silent) {
    applyServicesSnapshot(cached.data)
    loading.value = false
    if (services.value.length > 0 && !selectedService.value) {
      await restoreCatalogSelection()
    }
    if (!cached.isStale) {
      return
    }
    // Cached snapshot is soft-stale: refresh silently in the background.
    void loadServices({ force: true, silent: true })
    return
  }

  if (!options.silent) {
    loading.value = true
  }
  try {
    const snap = await smsCatalogCache.fetchServices(fetchRemoteServices, { force: options.force })
    if (serviceOff.value) return
    applyServicesSnapshot(snap)
    if (services.value.length > 0 && !selectedService.value) {
      await restoreCatalogSelection()
    }
  } catch {
    if (!options.silent && services.value.length === 0) {
      catalogUnavailable.value = true
    }
  } finally {
    if (!options.silent) {
      loading.value = false
    }
  }
}

const selectService = async (
  svc: SmsServiceItem,
  options: { force?: boolean; silent?: boolean; preserveCountry?: boolean } = {},
) => {
  const sameService = selectedService.value?.service_code === svc.service_code
  const preserveCountry = options.preserveCountry ?? (sameService && Boolean(options.silent))
  selectedService.value = svc
  serviceCode.value = svc.service_code
  if (!sameService) countries.value = []
  if (!preserveCountry) countryCode.value = ''
  const seq = ++countryRequestSeq

  const cached = !options.force ? smsCatalogCache.readCountries(svc.service_code) : null
  if (cached && !options.silent) {
    applyCountriesSnapshot(cached.data.items)
    countriesLoading.value = false
    if (!cached.isStale) {
      return
    }
    // Soft-stale cache: silently refresh in background while keeping UI snappy.
    void selectService(svc, { force: true, silent: true, preserveCountry: true })
    return
  }

  if (!options.silent) {
    countriesLoading.value = true
  }
  try {
    const snap = await smsCatalogCache.fetchCountries(svc.service_code, fetchRemoteCountries, {
      force: options.force,
    })
    if (seq !== countryRequestSeq || selectedService.value?.service_code !== svc.service_code) {
      return
    }
    applyCountriesSnapshot(snap.items)
  } catch {
    if (!options.silent && seq === countryRequestSeq) {
      countries.value = []
    }
  } finally {
    if (!options.silent && seq === countryRequestSeq) {
      countriesLoading.value = false
    }
  }
}

// Never send a raw URL value to the country API. Resolve both choices against the current catalog.
const restoreCatalogSelection = async () => {
  if (disabled.value) return
  const service = services.value.find(item => item.service_code === serviceCode.value) ?? services.value[0]
  if (!service) return
  if (selectedService.value?.service_code === service.service_code && countries.value.length) {
    serviceCode.value = service.service_code
    applyCountriesSnapshot(countries.value)
    return
  }
  await selectService(service, { preserveCountry: true })
}
const validCatalogCode = (value: string) => /^[\w-]{1,64}$/.test(value)
usePageState({
  service: queryString(serviceCode, validCatalogCode),
  country: queryString(countryCode, validCatalogCode),
}, { onRestore: restoreCatalogSelection })
usePageState({ tab: queryChoice(mobileTab, ['buy', 'orders']) }, { enabled: () => userAuthStore.isAuthenticated })

const silentRefreshCatalog = async () => {
  if (disabled.value || loading.value) return
  await loadServices({ force: true, silent: true })
  if (!disabled.value && selectedService.value) {
    await selectService(selectedService.value, { force: true, silent: true, preserveCountry: true })
  }
}

const loadWalletAndHistory = async (autoResumeMobileSheet = false) => {
  if (!userAuthStore.isAuthenticated) return
  try {
    const [wRes, hRes] = await Promise.all([
      walletAPI.account(),
      smsVerifyAPI.listOrders({ page: 1, page_size: 20 }),
    ])
    walletBalance.value = String(wRes.data?.data?.balance ?? '0.00')
    history.value = Array.isArray(hRes.data?.data?.items) ? hRes.data.data.items : []
    if (!activeOrder.value) {
      const waiting = findActiveWaitingOrder(history.value)
      if (waiting) {
        activeOrder.value = waiting
        if (autoResumeMobileSheet && isMobileViewport() && shouldAutoOpenMobileSheet(waiting, dismissedOrderNo.value)) {
          mobileSheetOpen.value = true
        }
      }
    }
  } catch {
    // non-fatal
  }
}

const loadMyCoupons = async () => {
  if (!userAuthStore.isAuthenticated) {
    myCoupons.value = []
    return
  }
  try {
    const res = await enterpriseAPI.myCoupons({ status: 'available', page: 1, page_size: 20 })
    const rows = Array.isArray(res.data?.data) ? (res.data.data as UserPersonalCouponData[]) : []
    myCoupons.value = rows.filter((item) => item && item.status === 'available' && item.is_active)
  } catch {
    myCoupons.value = []
  }
}

const clearCoupon = () => {
  couponPreviewSeq += 1
  couponInput.value = ''
  appliedCouponCode.value = ''
  couponPreview.value = null
  couponError.value = ''
}

const applyCoupon = async (overrideCode?: string) => {
  const code = String(overrideCode ?? couponInput.value).trim()
  if (!code) {
    clearCoupon()
    return
  }
  if (!selectedService.value || !selectedCountry.value || !userAuthStore.isAuthenticated) return
  couponInput.value = code
  couponApplying.value = true
  couponError.value = ''
  actionError.value = ''
  const seq = ++couponPreviewSeq
  try {
    const res = await smsVerifyAPI.previewOrder({
      service_code: selectedService.value.service_code,
      country_code: selectedCountry.value.country_code,
      coupon_code: code,
    })
    if (seq !== couponPreviewSeq) return
    const preview = res.data?.data as SmsCouponPreviewLike | undefined
    if (preview) {
      couponPreview.value = preview
      appliedCouponCode.value = String(preview.coupon_code || code).trim()
    }
  } catch (err: any) {
    if (seq !== couponPreviewSeq) return
    couponPreview.value = null
    appliedCouponCode.value = ''
    couponError.value = err?.message || t('smsVerify.couponInvalidFallback')
  } finally {
    if (seq === couponPreviewSeq) {
      couponApplying.value = false
    }
  }
}

const toggleQuickCoupon = (code: string) => {
  if (appliedCouponCode.value === code) {
    clearCoupon()
    return
  }
  void applyCoupon(code)
}

const handleAcquireNumber = async () => {
  if (!selectedService.value || !selectedCountry.value || submitting.value) return
  actionError.value = ''
  couponError.value = ''
  submitting.value = true
  const codeToSend = (appliedCouponCode.value || couponInput.value.trim()) || undefined
  try {
    const res = await smsVerifyAPI.createOrder({
      service_code: selectedService.value.service_code,
      country_code: selectedCountry.value.country_code,
      coupon_code: codeToSend,
    })
    const created = res.data?.data as SmsOrder | undefined
    if (created) {
      clearCoupon()
      activeOrder.value = created
      dismissedOrderNo.value = ''
      dismissedReceivedOrderNo.value = ''
      syncOrderIntoHistory(created)
      await presentActiveOrder()
      await Promise.all([loadWalletAndHistory(false), loadMyCoupons()])
    }
  } catch (err: any) {
    actionError.value = err?.message || t('smsVerify.acquireFailed')
  } finally {
    submitting.value = false
  }
}

const refreshActiveOrder = async () => {
  if (!activeOrder.value?.order_no || refreshingOrder.value) return
  refreshingOrder.value = true
  try {
    const res = await smsVerifyAPI.getOrder(activeOrder.value.order_no)
    const fresh = res.data?.data as SmsOrder | undefined
    if (fresh) {
      activeOrder.value = fresh
      syncOrderIntoHistory(fresh)
      if (!isSmsOrderLive(fresh.status)) {
        await Promise.all([loadWalletAndHistory(false), loadMyCoupons()])
      }
    }
  } catch {
    // ignore transient poll failures
  } finally {
    refreshingOrder.value = false
  }
}

const handleCancelOrder = async () => {
  if (!activeOrder.value?.order_no || cancelling.value) return
  actionError.value = ''
  cancelling.value = true
  try {
    const res = await smsVerifyAPI.cancelOrder(activeOrder.value.order_no)
    const cancelled = res.data?.data as SmsOrder | undefined
    if (cancelled) {
      activeOrder.value = cancelled
      syncOrderIntoHistory(cancelled)
    }
    await Promise.all([loadWalletAndHistory(false), loadMyCoupons()])
  } catch (err: any) {
    actionError.value = err?.message || t('smsVerify.cancelFailed')
  } finally {
    cancelling.value = false
  }
}

const handleVisibilityChange = () => {
  if (document.visibilityState !== 'visible') return
  if (isActiveOrderLive.value) {
    nowMs.value = Date.now()
    void refreshActiveOrder()
  }
  const cached = smsCatalogCache.readServices()
  if (!cached || cached.isStale) {
    void silentRefreshCatalog()
  }
}

const updateDesktopDockVisibility = () => {
  if (!activeOrder.value || !activeOrderCardRef.value || isMobileViewport()) {
    desktopCardScrolledPast.value = false
    return
  }
  const rect = activeOrderCardRef.value.getBoundingClientRect()
  desktopCardScrolledPast.value = rect.bottom < 92
}

const handleWindowResize = () => {
  if (!isMobileViewport() && mobileSheetOpen.value) {
    mobileSheetOpen.value = false
  }
  updateDesktopDockVisibility()
}

const handleKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Escape' && mobileSheetOpen.value) {
    minimizeMobileSheet()
  }
}

watch(mobileSheetOpen, (open) => {
  if (typeof document === 'undefined') return
  document.body.style.overflow = open && isMobileViewport() ? 'hidden' : ''
})

watch(serviceOff, (off) => {
  if (!off) void loadServices({ force: true })
})

watch(activeOrder, async () => {
  await nextTick()
  updateDesktopDockVisibility()
})

watch(
  [() => selectedService.value?.service_code, () => selectedCountry.value?.country_code],
  ([svcCode, countryCode]) => {
    if (!svcCode || !countryCode) {
      couponPreview.value = null
      return
    }
    if (appliedCouponCode.value) {
      void applyCoupon(appliedCouponCode.value)
    }
  },
)

onMounted(async () => {
  await loadServices()
  await Promise.all([loadWalletAndHistory(true), loadMyCoupons()])
  tickTimer = window.setInterval(() => {
    nowMs.value = Date.now()
  }, 1000)
  pollTimer = window.setInterval(() => {
    if (isActiveOrderLive.value && document.visibilityState === 'visible') {
      void refreshActiveOrder()
    }
  }, 5000)
  catalogRefreshTimer = window.setInterval(() => {
    if (document.visibilityState === 'visible') {
      void silentRefreshCatalog()
    }
  }, SMS_CATALOG_AUTO_REFRESH_MS)
  document.addEventListener('visibilitychange', handleVisibilityChange)
  window.addEventListener('scroll', updateDesktopDockVisibility, { passive: true })
  window.addEventListener('resize', handleWindowResize)
  window.addEventListener('keydown', handleKeydown)
  await nextTick()
  updateDesktopDockVisibility()
})

onUnmounted(() => {
  if (tickTimer !== null) clearInterval(tickTimer)
  if (pollTimer !== null) clearInterval(pollTimer)
  if (catalogRefreshTimer !== null) clearInterval(catalogRefreshTimer)
  if (highlightTimer !== null) clearTimeout(highlightTimer)
  if (typeof document !== 'undefined') {
    document.body.style.overflow = ''
    document.removeEventListener('visibilitychange', handleVisibilityChange)
  }
  if (typeof window !== 'undefined') {
    window.removeEventListener('scroll', updateDesktopDockVisibility)
    window.removeEventListener('resize', handleWindowResize)
    window.removeEventListener('keydown', handleKeydown)
  }
})
</script>
