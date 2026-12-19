<template>
  <div class="pb-16 pt-6 lg:pt-8">
    <div class="sp-container">
      <!-- Minimal Header + Step Pill -->
      <div class="mb-8 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 class="text-[28px] font-semibold tracking-[-0.03em] text-foreground sm:text-[34px]">
            {{ t('checkout.title') }}
          </h1>
          <p class="mt-1 text-sm text-muted-foreground">{{ t('checkout.subtitle') }}</p>
        </div>

        <CheckoutSteps plain current-step="checkout" class="sp-checkout-steps w-full sm:w-[26rem]" />
      </div>

      <EmptyState
        v-if="cartItems.length === 0"
        icon="cart"
        :title="t('checkout.empty')"
        :action-label="t('checkout.emptyAction')"
        action-to="/products"
      />

      <div v-else class="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_430px] lg:gap-8">
        <!-- Left Column: Items, Manual Form, Order Contact, Coupon, Invoice -->
        <div class="space-y-5">
          <!-- Order Items -->
          <section class="sp-card p-6">
            <h2 class="border-b border-border/80 pb-3.5 text-sm font-semibold text-foreground">
              {{ t('checkout.itemsTitle') }}
            </h2>
            <div class="mt-3 divide-y divide-border/70">
              <div
                v-for="item in cartItems"
                :key="cartItemKey(item)"
                class="flex items-center gap-3.5 py-3.5 first:pt-1 last:pb-0"
              >
                <div class="h-14 w-14 shrink-0 overflow-hidden rounded-[14px] border border-border bg-secondary/50">
                  <SmartImage :src="checkoutItemImage(item)" alt="" img-class="h-full w-full object-cover" />
                </div>
                <div class="min-w-0 flex-1">
                  <RouterLink
                    :to="`/products/${item.slug}`"
                    class="line-clamp-2 text-sm font-semibold text-foreground transition-opacity hover:opacity-75"
                  >
                    {{ getLocalizedText(item.title) }}
                  </RouterLink>
                  <p class="mt-0.5 text-xs text-muted-foreground">
                    <template v-if="itemSkuDisplay(item)">{{ itemSkuDisplay(item) }} · </template>× {{ item.quantity }}
                  </p>
                  <p
                    v-if="itemStockHint(item)"
                    class="mt-0.5 text-xs"
                    :class="itemStockExceeded(item) ? 'font-semibold text-warning' : 'text-muted-foreground'"
                  >
                    {{ itemStockHint(item) }}
                  </p>
                </div>
                <div class="shrink-0 text-right font-mono tabular-nums">
                  <div class="text-sm font-semibold text-foreground">
                    {{ checkoutItemPriceParts(item).integer }}{{ checkoutItemPriceParts(item).decimal }} {{ checkoutItemCurrency }}
                  </div>
                  <div v-if="checkoutItemHasPriceDiscount(item)" class="text-[11px] text-muted-foreground line-through">
                    {{ checkoutItemOriginalPriceParts(item).integer }}{{ checkoutItemOriginalPriceParts(item).decimal }}
                  </div>
                </div>
              </div>
            </div>
          </section>

          <!-- Manual Delivery Form -->
          <CheckoutManualForm
            class="sp-card!"
            :manual-form-products="manualFormProducts"
            v-model="manualFormData"
            :submit-attempted="submitAttempted"
            :get-manual-field-label="getManualFieldLabel"
            :get-manual-field-placeholder="getManualFieldPlaceholder"
            :manual-field-error="manualFieldError"
          />

          <!-- Order notifications and guest lookup -->
          <section v-if="!userAuthStore.isAuthenticated" class="sp-card space-y-4 p-5 sm:p-6">
            <div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
              <h2 class="inline-flex items-center gap-2 text-sm font-semibold text-foreground">
                <Mail class="size-4" aria-hidden="true" />
                {{ t('checkout.modeTitle') }}
              </h2>
              <RouterLink :to="checkoutLoginTo" class="inline-flex min-h-8 items-center gap-1 text-xs font-medium text-[var(--sp-ink-2)] hover:text-foreground hover:underline">
                {{ t('spotlight.checkout.signIn') }}
                <ArrowRight class="size-3.5" aria-hidden="true" />
              </RouterLink>
            </div>
            <template v-if="isGuestCheckout">
              <p id="sp-guest-purpose" class="flex items-start gap-2 rounded-[14px] bg-[var(--sp-emerald-soft)] px-3.5 py-3 text-[13px] leading-relaxed text-foreground">
                <ShieldCheck class="mt-0.5 size-4 shrink-0 text-[var(--sp-emerald)]" aria-hidden="true" />
                {{ t('spotlight.checkout.guestNotice') }}
              </p>
              <div>
                <label for="sp-guest-email" class="mb-1.5 block text-[13px] font-medium text-foreground">{{ t('checkout.guestEmail') }}</label>
                <Input id="sp-guest-email" v-model="guestEmail" type="email" autocomplete="email" required
                  aria-describedby="sp-guest-purpose sp-guest-email-hint" class="h-11 rounded-[12px] text-base sm:text-sm"
                  :placeholder="t('checkout.guestEmailPlaceholder')" />
                <p id="sp-guest-email-hint" class="mt-1.5 text-xs leading-relaxed text-[var(--sp-ink-2)]">
                  {{ t(hasDirectItems ? 'spotlight.checkout.rechargeEmailHint' : 'checkout.guestInstructions.email') }}
                </p>
              </div>
              <div>
                <label for="sp-guest-password" class="mb-1.5 block text-[13px] font-medium text-foreground">{{ t('checkout.guestPassword') }}</label>
                <Input id="sp-guest-password" v-model="guestPassword" type="password" autocomplete="new-password" required
                  aria-describedby="sp-guest-purpose sp-guest-password-hint" class="h-11 rounded-[12px] text-base sm:text-sm"
                  :placeholder="t('checkout.guestPasswordPlaceholder')" />
                <p id="sp-guest-password-hint" class="mt-1.5 text-xs leading-relaxed text-[var(--sp-ink-2)]">
                  {{ t('spotlight.checkout.lookupHint', { orders: t('spotlight.nav.myOrders') }) }}
                </p>
              </div>
              <div v-if="guestCaptchaEnabled">
                <ImageCaptcha
                  v-if="captchaProvider === 'image'"
                  ref="guestImageCaptchaRef"
                  v-model="guestCaptchaPayload"
                  @config-stale="handleGuestCaptchaConfigStale"
                />
                <TurnstileCaptcha
                  v-else-if="captchaProvider === 'turnstile'"
                  ref="guestTurnstileRef"
                  v-model="guestTurnstileToken"
                  :site-key="guestTurnstileSiteKey"
                />
              </div>
            </template>
            <p v-else class="text-[13px] text-[var(--sp-ink-2)]">
              {{ t('spotlight.checkout.memberHint', { orders: t('spotlight.nav.myOrders') }) }}
            </p>
          </section>

          <!-- Keep the code in the checkout model when the disclosure is closed. -->
          <details v-if="!isResellerTenant" :open="availablePersonalCoupons.length > 0 || Boolean(couponCode.trim())" class="sp-card group min-w-0">
            <summary class="flex cursor-pointer list-none items-center gap-2 rounded-[inherit] px-5 py-4 text-sm font-semibold text-foreground sm:px-6 [&::-webkit-details-marker]:hidden">
              <TicketPercent class="size-4 shrink-0" aria-hidden="true" />
              <span class="shrink-0">{{ t('checkout.couponTitle') }}</span>
              <span class="ml-auto truncate text-xs font-normal text-[var(--sp-ink-2)] group-open:hidden">
                {{ couponCode.trim() || t('spotlight.checkout.enterCoupon') }}
              </span>
              <ChevronDown class="size-4 shrink-0 text-muted-foreground group-open:ml-auto group-open:rotate-180 motion-safe:transition-transform" aria-hidden="true" />
            </summary>
            <div class="px-5 pb-5 sm:px-6 sm:pb-6">
              <Input id="sp-coupon" v-model="couponCode" autocomplete="off" :aria-label="t('checkout.couponTitle')"
                class="h-11 rounded-[12px] text-base sm:text-sm" :placeholder="t('checkout.couponPlaceholder')" />
              <CheckoutPersonalCoupons
                :coupons="availablePersonalCoupons"
                :selected-code="couponCode"
                :currency="previewCurrency"
                @select="selectPersonalCoupon"
              />
            </div>
          </details>

          <!-- Enterprise Invoice -->
          <section v-if="invoiceEnabled" class="sp-card p-6 space-y-3.5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <label class="inline-flex cursor-pointer items-center gap-2.5 text-sm font-semibold text-foreground">
                <Checkbox :model-value="invoiceRequested" @update:model-value="invoiceRequested = Boolean($event)" />
                <span>{{ t('invoice.checkoutToggle') }}</span>
                <span class="rounded-full bg-secondary px-2 py-0.5 font-mono text-[11px] font-semibold text-foreground">
                  +{{ invoiceRatePercent }}%
                </span>
              </label>
              <RouterLink to="/invoice" class="text-xs font-medium text-muted-foreground hover:text-foreground">
                {{ t('invoice.viewPolicyAndCalc') }} →
              </RouterLink>
            </div>
            <p class="text-xs text-muted-foreground">{{ t('invoice.checkoutHint', { rate: invoiceRatePercent }) }}</p>
            <div v-if="invoiceRequested" class="grid grid-cols-1 gap-3 pt-1 sm:grid-cols-2">
              <div class="sm:col-span-2">
                <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('invoice.fields.type') }} *</label>
                <div class="grid grid-cols-2 gap-2.5">
                  <button
                    type="button"
                    class="flex items-center justify-between gap-2 rounded-[11px] border px-3.5 py-2.5 text-left text-xs font-semibold transition-colors"
                    :class="invoiceType === 'normal' ? 'border-foreground bg-secondary text-foreground' : 'border-border bg-background text-muted-foreground hover:border-foreground/40 hover:text-foreground'"
                    @click="invoiceType = 'normal'"
                  >
                    <span class="truncate">{{ t('invoice.types.normal') }}</span>
                    <span class="shrink-0 font-mono text-[11px]">+{{ invoiceNormalRatePercent }}%</span>
                  </button>
                  <button
                    type="button"
                    class="flex items-center justify-between gap-2 rounded-[11px] border px-3.5 py-2.5 text-left text-xs font-semibold transition-colors"
                    :class="invoiceType === 'special' ? 'border-foreground bg-secondary text-foreground' : 'border-border bg-background text-muted-foreground hover:border-foreground/40 hover:text-foreground'"
                    @click="invoiceType = 'special'"
                  >
                    <span class="truncate">{{ t('invoice.types.special') }}</span>
                    <span class="shrink-0 font-mono text-[11px]">+{{ invoiceSpecialRatePercent }}%</span>
                  </button>
                </div>
              </div>
              <div class="relative">
                <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('invoice.fields.title') }} *</label>
                <Input
                  v-model="invoiceTitle"
                  autocomplete="off"
                  class="h-10 rounded-[11px]"
                  :placeholder="t('invoice.fields.titlePlaceholder')"
                  @input="handleInvoiceTitleInput"
                  @focus="handleInvoiceTitleFocus"
                  @blur="handleInvoiceTitleBlur"
                  @keydown="handleInvoiceTitleKeydown"
                />
                <div
                  v-if="invoiceTitleDropdownOpen && (invoiceTitleSuggestions.length > 0 || invoiceTitleSearching)"
                  class="absolute left-0 right-0 top-full z-30 mt-1 max-h-60 overflow-y-auto rounded-2xl border border-border bg-popover p-1 shadow-lg"
                >
                  <div v-if="invoiceTitleSearching && invoiceTitleSuggestions.length === 0" class="px-3 py-2 text-xs text-muted-foreground">
                    {{ t('invoice.fields.searchingTitles') }}
                  </div>
                  <button
                    v-for="(item, idx) in invoiceTitleSuggestions"
                    :key="`${item.title}-${item.tax_no}-${idx}`"
                    type="button"
                    class="flex w-full flex-col gap-0.5 rounded-xl px-3 py-2 text-left transition-colors"
                    :class="idx === invoiceTitleActiveIndex ? 'bg-secondary text-foreground' : 'hover:bg-secondary/60'"
                    @mousedown.prevent="selectInvoiceTitleSuggestion(item)"
                  >
                    <div class="flex items-center justify-between gap-2">
                      <span class="truncate text-xs font-semibold text-foreground">{{ item.title }}</span>
                      <span class="shrink-0 rounded bg-secondary px-1.5 py-0.5 text-[10px] text-muted-foreground">
                        {{ item.source === 'external' ? t('invoice.fields.sourceExternal') : t('invoice.fields.sourceHistory') }}
                      </span>
                    </div>
                    <span v-if="item.tax_no" class="font-mono text-[11px] text-muted-foreground">{{ item.tax_no }}</span>
                  </button>
                </div>
              </div>
              <div>
                <label class="mb-1 block text-xs font-medium text-muted-foreground">
                  {{ t('invoice.fields.taxNo') }}<span v-if="invoiceType === 'special'"> *</span>
                </label>
                <Input
                  v-model="invoiceTaxNo"
                  class="h-10 rounded-[11px]"
                  :placeholder="invoiceType === 'special' ? t('invoice.fields.taxNoRequiredPlaceholder') : t('invoice.fields.taxNoPlaceholder')"
                />
              </div>
              <div>
                <div class="mb-1 flex items-center justify-between gap-2">
                  <label class="text-xs font-medium text-muted-foreground">{{ t('invoice.fields.email') }} *</label>
                  <label
                    v-if="canSyncInvoiceEmail"
                    class="inline-flex cursor-pointer select-none items-center gap-1.5 text-[11px] font-medium text-foreground"
                  >
                    <Checkbox
                      :model-value="invoiceSyncEmail"
                      @update:model-value="invoiceSyncEmail = Boolean($event)"
                    />
                    <span>{{ userAuthStore.isAuthenticated ? t('invoice.fields.syncAccountEmail') : t('invoice.fields.syncGuestEmail') }}</span>
                  </label>
                </div>
                <Input
                  v-model="invoiceEmail"
                  type="email"
                  class="h-10 rounded-[11px]"
                  :disabled="canSyncInvoiceEmail && invoiceSyncEmail"
                  :placeholder="invoiceSyncEmail && !userAuthStore.isAuthenticated ? t('invoice.fields.syncGuestEmailPlaceholder') : t('invoice.fields.emailPlaceholder')"
                />
              </div>
              <div>
                <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('invoice.fields.remark') }}</label>
                <Input v-model="invoiceRemark" class="h-10 rounded-[11px]" :placeholder="t('invoice.fields.remarkPlaceholder')" />
              </div>
            </div>
          </section>
          <p v-else-if="showInvoiceSplitHint" class="sp-card px-6 py-4 text-sm leading-relaxed text-muted-foreground">
            {{ t('invoice.splitOrderHint') }}
          </p>
        </div>

        <!-- Right Sticky Payment & Summary Card (430px) -->
        <aside class="sp-card p-6 sm:p-7 lg:sticky lg:top-24 space-y-5">
          <h2 class="border-b border-border/80 pb-3.5 text-sm font-semibold text-foreground">
            {{ t('cart.summaryTitle') }}
          </h2>

          <Alert v-if="checkoutAlert" :variant="pageAlertVariant(checkoutAlert.level)">
            <AlertDescription :class="pageAlertToneClass(checkoutAlert.level)">{{ checkoutAlert.message }}</AlertDescription>
          </Alert>

          <div class="space-y-2 text-xs">
            <div class="flex justify-between text-muted-foreground">
              <span>{{ t('cart.itemsCount') }}</span>
              <span class="font-mono font-semibold tabular-nums text-foreground">{{ totalItems }}</span>
            </div>
            <div class="flex justify-between text-muted-foreground">
              <span>{{ t('checkout.previewOriginal') }}</span>
              <span class="font-mono font-semibold tabular-nums text-foreground">{{ formatPrice(previewOriginal, previewCurrency) }}</span>
            </div>
            <div v-if="hasPositiveAmount(previewCoupon)" class="flex justify-between text-emerald-600 dark:text-emerald-400">
              <span>{{ t('checkout.previewCoupon') }}</span>
              <span class="font-mono tabular-nums">{{ formatDiscountPrice(previewCoupon, previewCurrency) }}</span>
            </div>
            <div v-if="hasPositiveAmount(previewPromotion)" class="flex justify-between text-emerald-600 dark:text-emerald-400">
              <span>{{ t('checkout.previewPromotion') }}</span>
              <span class="font-mono tabular-nums">{{ formatDiscountPrice(previewPromotion, previewCurrency) }}</span>
            </div>
            <div v-if="hasPositiveAmount(previewWholesale)" class="flex justify-between text-emerald-600 dark:text-emerald-400">
              <span>{{ t('checkout.previewWholesale') }}</span>
              <span class="font-mono tabular-nums">{{ formatDiscountPrice(previewWholesale, previewCurrency) }}</span>
            </div>
            <div v-if="hasPositiveAmount(previewMemberDiscount)" class="flex justify-between text-emerald-600 dark:text-emerald-400">
              <span>{{ t('checkout.previewMemberDiscount') }}</span>
              <span class="font-mono tabular-nums">{{ formatDiscountPrice(previewMemberDiscount, previewCurrency) }}</span>
            </div>
            <div v-if="hasPositiveAmount(previewEnterpriseDiscount)" class="flex justify-between text-emerald-600 dark:text-emerald-400">
              <span>{{ t('checkout.previewEnterpriseDiscount') }}</span>
              <span class="font-mono tabular-nums">{{ formatDiscountPrice(previewEnterpriseDiscount, previewCurrency) }}</span>
            </div>
            <div v-if="invoiceEnabled && invoiceRequested && hasPositiveAmount(previewInvoiceFee)" class="flex justify-between text-foreground">
              <span>{{ t('invoice.surchargeLabel', { rate: invoiceRatePercent }) }}</span>
              <span class="font-mono tabular-nums">+{{ formatPrice(previewInvoiceFee, previewCurrency) }}</span>
            </div>

            <div class="flex items-baseline justify-between border-t border-border/80 pt-3.5">
              <span class="text-sm font-semibold text-foreground">{{ t('checkout.previewTotal') }}</span>
              <span class="font-mono text-[26px] font-semibold leading-none tracking-[-0.03em] tabular-nums text-foreground">
                {{ formatPrice(previewTotal, previewCurrency) }}
              </span>
            </div>
            <div v-if="previewStatusText || canRetryDirectPreview" class="text-[11px] text-muted-foreground">
              {{ previewStatusText }}
              <button
                v-if="canRetryDirectPreview"
                type="button"
                class="ml-2 font-semibold text-foreground underline"
                @click="retryDirectPreview"
              >
                {{ t('errorBoundary.retry') }}
              </button>
            </div>
          </div>

          <!-- Wallet Balance -->
          <div v-if="showBalanceOption" class="space-y-1.5 rounded-[14px] border border-border bg-secondary/40 p-3.5 text-xs">
            <label class="flex cursor-pointer items-center justify-between gap-2">
              <span class="inline-flex items-center gap-2 font-semibold text-foreground">
                <Checkbox :model-value="useBalance" :disabled="walletOnlyPayment || walletLoading" @update:model-value="useBalance = Boolean($event)" />
                <span>{{ t('payment.useBalance') }}</span>
              </span>
              <span class="font-mono tabular-nums text-muted-foreground">{{ formatPrice(walletBalance, previewCurrency) }}</span>
            </label>
            <div v-if="useBalance" class="text-[11px] text-muted-foreground">
              {{ t('payment.walletDeductLabel') }}: {{ expectedWalletPaidDisplay }} · {{ t('payment.onlinePayLabel') }}: {{ expectedOnlinePayDisplay }}
            </div>
          </div>

          <!-- Payment Channels -->
          <div v-if="requiresOnlineChannel" class="space-y-2">
            <div class="text-xs font-medium text-muted-foreground">{{ t('checkout.paymentMethod') }}</div>
            <div v-if="paymentChannels.length" class="space-y-2">
              <button
                v-for="channel in paymentChannels"
                :key="channel.id"
                type="button"
                :disabled="isChannelDisabledForAmount(channel)"
                class="flex w-full items-center justify-between gap-3 rounded-[14px] border px-3.5 py-3 text-left transition-all disabled:opacity-45"
                :class="selectedChannelId === channel.id && !isChannelDisabledForAmount(channel)
                  ? 'border-[var(--sp-accent)] bg-[var(--sp-accent-soft)]'
                  : 'border-border bg-background/60 hover:border-hairline-strong'"
                @click="handleSelectChannel(channel)"
              >
                <div class="min-w-0 flex-1">
                  <div class="flex items-center gap-2.5">
                    <img v-if="channel.icon" :src="getImageUrl(channel.icon)" alt="" class="h-5 w-5 shrink-0 rounded object-contain" />
                    <span class="truncate text-xs font-semibold text-foreground">{{ channel.name }}</span>
                  </div>
                  <div v-if="channel.fee_policy === 'customer_surcharge'" class="mt-1 text-[10.5px] text-warning">
                    {{ t('payment.feeLabel') }}：{{ formatChannelFeeRate(channel) }} · {{ t('payment.fixedFeeLabel') }}：{{ formatChannelFixedFee(channel) }}
                  </div>
                  <div v-if="isChannelDisabledForAmount(channel)" class="mt-1 text-[10.5px] text-warning">
                    {{ channelAmountLimitHint(channel) }}
                  </div>
                </div>
                <span
                  class="grid h-4.5 w-4.5 shrink-0 place-items-center rounded-full border transition-colors"
                  :class="selectedChannelId === channel.id && !isChannelDisabledForAmount(channel)
                    ? 'border-[var(--sp-accent)] bg-[var(--sp-accent)] text-white'
                    : 'border-hairline-strong bg-card'"
                >
                  <Check v-if="selectedChannelId === channel.id && !isChannelDisabledForAmount(channel)" class="h-3 w-3" :stroke-width="3" />
                </span>
              </button>
            </div>
            <div v-else class="text-xs text-muted-foreground">{{ t('checkout.noPaymentChannels') }}</div>
          </div>
          <div v-else class="text-xs font-medium text-emerald-600 dark:text-emerald-400">
            {{ t('checkout.walletCoversAll') }}
          </div>

          <GroupCheckout v-if="groupIntent" :quote="groupQuote" :confirmed="groupConfirmed" :loading="previewLoading"
            :busy="submitting" @choose="chooseGroup" />
          <GroupOfferHint v-else-if="isBuyNowMode && userAuthStore.isAuthenticated && cartItems[0]?.quantity === 1"
            checkout :product-id="cartItems[0].productId" :sku-id="cartItems[0].skuId" />
          <button
            type="button"
            :disabled="!canSubmit"
            class="sp-btn-primary inline-flex h-12 w-full items-center justify-center gap-1.5 text-[15px] font-semibold"
            @click="handleSubmit"
          >
            <span>{{ submitting ? t('checkout.submitting') : groupConfirmed ? t('groupBuy.pay', { amount: expectedOnlinePayDisplay }) : t('checkout.submitButton') }}</span>
            <ArrowRight v-if="!submitting" class="h-4 w-4" />
          </button>
          <p class="text-[11px] leading-relaxed text-muted-foreground">{{ t('checkout.submitHint') }}</p>
        </aside>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import GroupCheckout from '@/components/groupBuy/GroupCheckout.vue'
import GroupOfferHint from '@/components/groupBuy/GroupOfferHint.vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Check, ChevronDown, Mail, ShieldCheck, TicketPercent } from 'lucide-vue-next'
import { pageAlertToneClass, pageAlertVariant } from '../../utils/alerts'
import ImageCaptcha from '../../components/captcha/ImageCaptcha.vue'
import TurnstileCaptcha from '../../components/captcha/TurnstileCaptcha.vue'
import CheckoutManualForm from '../../components/checkout/CheckoutManualForm.vue'
import CheckoutSteps from '../../components/checkout/CheckoutSteps.vue'
import EmptyState from '../../components/EmptyState.vue'
import CheckoutPersonalCoupons from '../../components/checkout/CheckoutPersonalCoupons.vue'
import SmartImage from '../../components/SmartImage.vue'
import { Input } from '@/components/ui/input'
import { Checkbox } from '@/components/ui/checkbox'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { useCheckout } from '../../composables/useCheckout'

const { t } = useI18n()

const {
  userAuthStore, getLocalizedText, formatPrice, getImageUrl,
  cartItems, totalItems, cartItemKey, checkoutItemImage, itemSkuDisplay,
  itemStockExceeded, itemStockHint,
  checkoutItemCurrency, checkoutItemPriceParts, checkoutItemOriginalPriceParts, checkoutItemHasPriceDiscount,
  manualFormProducts, manualFormData, submitAttempted, getManualFieldLabel, getManualFieldPlaceholder, manualFieldError,
  couponCode, availablePersonalCoupons, selectPersonalCoupon, isResellerTenant,
  invoiceEnabled, showInvoiceSplitHint, invoiceRequested, invoiceType, invoiceNormalRatePercent, invoiceSpecialRatePercent, invoiceTitle, invoiceTaxNo,
  invoiceTitleSuggestions, invoiceTitleSearching, invoiceTitleDropdownOpen, invoiceTitleActiveIndex,
  handleInvoiceTitleInput, handleInvoiceTitleFocus, handleInvoiceTitleBlur, handleInvoiceTitleKeydown, selectInvoiceTitleSuggestion,
  invoiceEmail, invoiceSyncEmail, canSyncInvoiceEmail, invoiceRemark, invoiceRatePercent, previewInvoiceFee,
  checkoutLoginTo, hasDirectItems, isGuestCheckout, guestEmail, guestPassword,
  guestCaptchaEnabled, captchaProvider, guestCaptchaPayload, guestTurnstileToken, guestTurnstileSiteKey,
  guestImageCaptchaRef, guestTurnstileRef, handleGuestCaptchaConfigStale,
  previewCurrency, previewOriginal, previewCoupon, previewPromotion, previewWholesale, previewMemberDiscount, previewEnterpriseDiscount, previewTotal,
  previewStatusText, canRetryDirectPreview, retryDirectPreview, hasPositiveAmount, formatDiscountPrice, checkoutAlert,
  showBalanceOption, walletLoading, walletBalance, useBalance, walletOnlyPayment,
  expectedWalletPaidDisplay, expectedOnlinePayDisplay,
  requiresOnlineChannel, paymentChannels, selectedChannelId, isChannelDisabledForAmount, channelAmountLimitHint,
  handleSelectChannel, formatChannelFeeRate, formatChannelFixedFee,
  isBuyNowMode,
  groupIntent, groupQuote, groupConfirmed, chooseGroup, previewLoading,
  submitting, canSubmit, handleSubmit,
} = useCheckout()

void guestImageCaptchaRef
void guestTurnstileRef
</script>
