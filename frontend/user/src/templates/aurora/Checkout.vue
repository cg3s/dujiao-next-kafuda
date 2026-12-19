<template>
  <div class="pb-14">
    <!-- Hero + Steps -->
    <section class="au-page-hero">
      <div class="au-grid-bg" aria-hidden="true" />
      <div class="au-container relative py-7">
        <div class="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h1 class="text-2xl font-extrabold tracking-tight text-foreground">{{ t('checkout.title') }}</h1>
            <p class="mt-1 text-xs text-muted-foreground">{{ t('checkout.subtitle') }}</p>
          </div>
          <ol class="flex items-center gap-2 text-xs font-semibold">
            <li class="inline-flex items-center gap-1.5 rounded-full bg-primary px-3 py-1 text-primary-foreground">
              <span>1</span>
              <span>{{ t('checkout.title') }}</span>
            </li>
            <span class="text-muted-foreground">—</span>
            <li class="inline-flex items-center gap-1.5 rounded-full border border-border bg-card px-3 py-1 text-muted-foreground">
              <span>2</span>
              <span>{{ t('payment.title') }}</span>
            </li>
          </ol>
        </div>
      </div>
    </section>

    <div class="au-container mt-7">
      <EmptyState
        v-if="cartItems.length === 0"
        icon="cart"
        :title="t('checkout.empty')"
        :action-label="t('checkout.emptyAction')"
        action-to="/products"
      />

      <div v-else class="grid grid-cols-1 items-start gap-6 lg:grid-cols-12">
        <!-- Left 7 cols -->
        <div class="space-y-5 lg:col-span-7">
          <!-- Items -->
          <section class="au-card p-5">
            <h2 class="border-b border-border pb-3 text-sm font-bold text-foreground">{{ t('checkout.itemsTitle') }}</h2>
            <div class="mt-3 divide-y divide-border">
              <div
                v-for="item in cartItems"
                :key="cartItemKey(item)"
                class="flex items-center gap-3.5 py-3 first:pt-1 last:pb-0"
              >
                <div class="h-14 w-14 shrink-0 overflow-hidden rounded-xl border border-border bg-secondary">
                  <SmartImage :src="checkoutItemImage(item)" alt="" img-class="h-full w-full object-cover" />
                </div>
                <div class="min-w-0 flex-1">
                  <RouterLink :to="`/products/${item.slug}`" class="line-clamp-2 text-sm font-semibold text-foreground hover:text-primary">
                    {{ getLocalizedText(item.title) }}
                  </RouterLink>
                  <p class="mt-0.5 text-xs text-muted-foreground">
                    <template v-if="itemSkuDisplay(item)">{{ itemSkuDisplay(item) }} · </template>× {{ item.quantity }}
                  </p>
                  <p v-if="itemStockHint(item)" class="mt-0.5 text-xs" :class="itemStockExceeded(item) ? 'font-semibold text-warning' : 'text-muted-foreground'">
                    {{ itemStockHint(item) }}
                  </p>
                </div>
                <div class="shrink-0 text-right font-mono">
                  <div class="text-sm font-bold text-foreground">
                    {{ checkoutItemPriceParts(item).integer }}{{ checkoutItemPriceParts(item).decimal }} {{ checkoutItemCurrency }}
                  </div>
                  <div v-if="checkoutItemHasPriceDiscount(item)" class="text-[11px] text-muted-foreground line-through">
                    {{ checkoutItemOriginalPriceParts(item).integer }}{{ checkoutItemOriginalPriceParts(item).decimal }}
                  </div>
                </div>
              </div>
            </div>
          </section>

          <CheckoutManualForm
            class="au-card!"
            :manual-form-products="manualFormProducts"
            v-model="manualFormData"
            :submit-attempted="submitAttempted"
            :get-manual-field-label="getManualFieldLabel"
            :get-manual-field-placeholder="getManualFieldPlaceholder"
            :manual-field-error="manualFieldError"
          />

          <!-- Coupon -->
          <section v-if="!isResellerTenant" class="au-card p-5 space-y-2.5">
            <label for="au-coupon" class="text-sm font-bold text-foreground">{{ t('checkout.couponTitle') }}</label>
            <Input id="au-coupon" v-model="couponCode" :placeholder="t('checkout.couponPlaceholder')" />
            <CheckoutPersonalCoupons
              :coupons="availablePersonalCoupons"
              :selected-code="couponCode"
              :currency="previewCurrency"
              @select="selectPersonalCoupon"
            />
          </section>

          <!-- Invoice -->
          <section v-if="invoiceEnabled" class="au-card p-5 space-y-3.5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <label class="inline-flex items-center gap-2.5 cursor-pointer text-sm font-bold text-foreground">
                <Checkbox :model-value="invoiceRequested" @update:model-value="invoiceRequested = Boolean($event)" />
                <span>{{ t('invoice.checkoutToggle') }}</span>
                <span class="rounded-full bg-primary/10 px-2 py-0.5 text-[11px] font-semibold text-primary">
                  +{{ invoiceRatePercent }}%
                </span>
              </label>
              <RouterLink to="/invoice" class="text-xs font-medium text-primary hover:underline">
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
                    class="flex items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-left text-xs font-semibold transition-colors"
                    :class="invoiceType === 'normal' ? 'border-primary bg-primary/10 text-primary' : 'border-border bg-background text-foreground hover:border-primary/40'"
                    @click="invoiceType = 'normal'"
                  >
                    <span class="truncate">{{ t('invoice.types.normal') }}</span>
                    <span class="shrink-0 font-mono text-[11px]">+{{ invoiceNormalRatePercent }}%</span>
                  </button>
                  <button
                    type="button"
                    class="flex items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-left text-xs font-semibold transition-colors"
                    :class="invoiceType === 'special' ? 'border-primary bg-primary/10 text-primary' : 'border-border bg-background text-foreground hover:border-primary/40'"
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
                  :placeholder="t('invoice.fields.titlePlaceholder')"
                  @input="handleInvoiceTitleInput"
                  @focus="handleInvoiceTitleFocus"
                  @blur="handleInvoiceTitleBlur"
                  @keydown="handleInvoiceTitleKeydown"
                />
                <div
                  v-if="invoiceTitleDropdownOpen && (invoiceTitleSuggestions.length > 0 || invoiceTitleSearching)"
                  class="absolute left-0 right-0 top-full z-30 mt-1 max-h-60 overflow-y-auto rounded-xl border border-border bg-popover p-1 shadow-lg"
                >
                  <div v-if="invoiceTitleSearching && invoiceTitleSuggestions.length === 0" class="px-3 py-2 text-xs text-muted-foreground">
                    {{ t('invoice.fields.searchingTitles') }}
                  </div>
                  <button
                    v-for="(item, idx) in invoiceTitleSuggestions"
                    :key="`${item.title}-${item.tax_no}-${idx}`"
                    type="button"
                    class="flex w-full flex-col gap-0.5 rounded-lg px-3 py-2 text-left transition-colors"
                    :class="idx === invoiceTitleActiveIndex ? 'bg-accent text-accent-foreground' : 'hover:bg-accent/60'"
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
                  :placeholder="invoiceType === 'special' ? t('invoice.fields.taxNoRequiredPlaceholder') : t('invoice.fields.taxNoPlaceholder')"
                />
              </div>
              <div>
                <div class="mb-1 flex items-center justify-between gap-2">
                  <label class="text-xs font-medium text-muted-foreground">{{ t('invoice.fields.email') }} *</label>
                  <label
                    v-if="canSyncInvoiceEmail"
                    class="inline-flex items-center gap-1.5 cursor-pointer select-none text-[11px] font-medium text-primary"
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
                  :disabled="canSyncInvoiceEmail && invoiceSyncEmail"
                  :placeholder="invoiceSyncEmail && !userAuthStore.isAuthenticated ? t('invoice.fields.syncGuestEmailPlaceholder') : t('invoice.fields.emailPlaceholder')"
                />
              </div>
              <div>
                <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('invoice.fields.remark') }}</label>
                <Input v-model="invoiceRemark" :placeholder="t('invoice.fields.remarkPlaceholder')" />
              </div>
            </div>
          </section>

          <p v-else-if="showInvoiceSplitHint" class="au-card px-5 py-4 text-sm leading-relaxed text-muted-foreground">
            {{ t('invoice.splitOrderHint') }}
          </p>

          <!-- Guest / Login Mode -->
          <section v-if="!userAuthStore.isAuthenticated" class="au-card p-5 space-y-4">
            <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-3">
              <h2 class="text-sm font-bold text-foreground">{{ t('checkout.modeTitle') }}</h2>
              <div class="inline-flex rounded-full bg-secondary p-1 text-xs font-semibold">
                <button
                  v-if="canGuestCheckout"
                  type="button"
                  class="h-8 rounded-full px-3.5 transition-colors"
                  :class="isGuestCheckout ? 'bg-primary text-primary-foreground' : 'text-muted-foreground'"
                  @click="checkoutMode = 'guest'"
                >
                  {{ t('checkout.guestPurchase') }}
                </button>
                <button
                  type="button"
                  class="h-8 rounded-full px-3.5 transition-colors"
                  :class="!isGuestCheckout ? 'bg-primary text-primary-foreground' : 'text-muted-foreground'"
                  @click="checkoutMode = 'member'"
                >
                  {{ t('checkout.memberPurchase') }}
                </button>
              </div>
            </div>

            <div v-if="isGuestCheckout" class="space-y-3">
              <div>
                <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('checkout.guestEmail') }}</label>
                <Input v-model="guestEmail" type="email" :placeholder="t('checkout.guestEmailPlaceholder')" />
              </div>
              <div>
                <label class="mb-1 block text-xs font-medium text-muted-foreground">{{ t('checkout.guestPassword') }}</label>
                <Input v-model="guestPassword" type="password" :placeholder="t('checkout.guestPasswordPlaceholder')" />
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
            </div>
            <div v-else class="text-xs text-muted-foreground">
              <RouterLink :to="checkoutLoginTo" class="font-semibold text-primary hover:underline">
                {{ t('checkout.goLogin') }}
              </RouterLink>
            </div>
          </section>
        </div>

        <!-- Right 5 cols: Sticky Summary -->
        <aside class="au-card p-5 lg:sticky lg:top-24 lg:col-span-5 space-y-4">
          <h2 class="border-b border-border pb-3 text-sm font-bold text-foreground">{{ t('cart.summaryTitle') }}</h2>

          <Alert v-if="checkoutAlert" :variant="pageAlertVariant(checkoutAlert.level)">
            <AlertDescription :class="pageAlertToneClass(checkoutAlert.level)">{{ checkoutAlert.message }}</AlertDescription>
          </Alert>

          <div class="space-y-2 text-xs">
            <div class="flex justify-between text-muted-foreground">
              <span>{{ t('cart.itemsCount') }}</span>
              <span class="font-mono font-semibold text-foreground">{{ totalItems }}</span>
            </div>
            <div class="flex justify-between text-muted-foreground">
              <span>{{ t('checkout.previewOriginal') }}</span>
              <span class="font-mono font-semibold text-foreground">{{ formatPrice(previewOriginal, previewCurrency) }}</span>
            </div>
            <div v-if="hasPositiveAmount(previewCoupon)" class="flex justify-between text-emerald-600 dark:text-emerald-400">
              <span>{{ t('checkout.previewCoupon') }}</span>
              <span class="font-mono">-{{ formatDiscountPrice(previewCoupon, previewCurrency) }}</span>
            </div>
            <div v-if="hasPositiveAmount(previewPromotion)" class="flex justify-between text-emerald-600 dark:text-emerald-400">
              <span>{{ t('checkout.previewPromotion') }}</span>
              <span class="font-mono">-{{ formatDiscountPrice(previewPromotion, previewCurrency) }}</span>
            </div>
            <div v-if="hasPositiveAmount(previewWholesale)" class="flex justify-between text-emerald-600 dark:text-emerald-400">
              <span>{{ t('checkout.previewWholesale') }}</span>
              <span class="font-mono">-{{ formatDiscountPrice(previewWholesale, previewCurrency) }}</span>
            </div>
            <div v-if="hasPositiveAmount(previewMemberDiscount)" class="flex justify-between text-emerald-600 dark:text-emerald-400">
              <span>{{ t('checkout.previewMemberDiscount') }}</span>
              <span class="font-mono">-{{ formatDiscountPrice(previewMemberDiscount, previewCurrency) }}</span>
            </div>
            <div v-if="hasPositiveAmount(previewEnterpriseDiscount)" class="flex justify-between text-emerald-600 dark:text-emerald-400">
              <span>{{ t('checkout.previewEnterpriseDiscount') }}</span>
              <span class="font-mono">{{ formatDiscountPrice(previewEnterpriseDiscount, previewCurrency) }}</span>
            </div>
            <div v-if="invoiceEnabled && invoiceRequested && hasPositiveAmount(previewInvoiceFee)" class="flex justify-between text-primary">
              <span>{{ t('invoice.surchargeLabel', { rate: invoiceRatePercent }) }}</span>
              <span class="font-mono">+{{ formatPrice(previewInvoiceFee, previewCurrency) }}</span>
            </div>
            <div class="flex items-baseline justify-between border-t border-border pt-3">
              <span class="text-sm font-bold text-foreground">{{ t('checkout.previewTotal') }}</span>
              <span class="font-mono text-2xl font-extrabold text-primary">{{ formatPrice(previewTotal, previewCurrency) }}</span>
            </div>
            <div v-if="previewStatusText || canRetryDirectPreview" class="text-[11px] text-muted-foreground">
              {{ previewStatusText }}
              <button v-if="canRetryDirectPreview" type="button" class="ml-2 font-semibold text-primary underline" @click="retryDirectPreview">
                {{ t('errorBoundary.retry') }}
              </button>
            </div>
          </div>

          <!-- Balance Option -->
          <div v-if="showBalanceOption" class="rounded-xl border border-border bg-secondary/40 p-3 text-xs space-y-1.5">
            <label class="flex items-center justify-between gap-2 cursor-pointer">
              <span class="inline-flex items-center gap-2 font-semibold text-foreground">
                <Checkbox :model-value="useBalance" :disabled="walletOnlyPayment || walletLoading" @update:model-value="useBalance = Boolean($event)" />
                <span>{{ t('payment.useBalance') }}</span>
              </span>
              <span class="font-mono text-muted-foreground">{{ formatPrice(walletBalance, previewCurrency) }}</span>
            </label>
            <div v-if="useBalance" class="text-[11px] text-muted-foreground">
              {{ t('payment.walletDeductLabel') }}: {{ expectedWalletPaidDisplay }} · {{ t('payment.onlinePayLabel') }}: {{ expectedOnlinePayDisplay }}
            </div>
          </div>

          <!-- Payment Channels -->
          <div v-if="requiresOnlineChannel" class="space-y-2">
            <div class="text-xs font-semibold text-foreground">{{ t('checkout.paymentMethod') }}</div>
            <div v-if="paymentChannels.length" class="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <button
                v-for="channel in paymentChannels"
                :key="channel.id"
                type="button"
                :disabled="isChannelDisabledForAmount(channel)"
                class="relative rounded-xl border p-3 text-left transition-all disabled:opacity-45"
                :class="selectedChannelId === channel.id && !isChannelDisabledForAmount(channel)
                  ? 'border-primary bg-primary/8 ring-1 ring-primary/30'
                  : 'border-border bg-background hover:border-primary/40'"
                @click="handleSelectChannel(channel)"
              >
                <span
                  v-if="selectedChannelId === channel.id && !isChannelDisabledForAmount(channel)"
                  class="absolute right-2 top-2 grid h-4 w-4 place-items-center rounded-full bg-primary text-primary-foreground"
                >
                  <Check class="h-2.5 w-2.5" :stroke-width="3" />
                </span>
                <div class="flex items-center gap-2 pr-4">
                  <img v-if="channel.icon" :src="getImageUrl(channel.icon)" alt="" class="h-5 w-5 shrink-0 rounded object-contain" />
                  <span class="truncate text-xs font-semibold text-foreground">{{ channel.name }}</span>
                </div>
                <div v-if="channel.fee_policy === 'customer_surcharge'" class="mt-1 text-[10px] text-warning">
                  {{ t('payment.feeLabel') }}：{{ formatChannelFeeRate(channel) }} · {{ t('payment.fixedFeeLabel') }}：{{ formatChannelFixedFee(channel) }}
                </div>
                <div v-if="isChannelDisabledForAmount(channel)" class="mt-1 text-[10px] text-warning">
                  {{ channelAmountLimitHint(channel) }}
                </div>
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
            class="au-btn-gradient inline-flex h-11 w-full items-center justify-center gap-1.5 rounded-full text-sm font-bold disabled:opacity-45"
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
import { ArrowRight, Check } from 'lucide-vue-next'
import { pageAlertToneClass, pageAlertVariant } from '../../utils/alerts'
import ImageCaptcha from '../../components/captcha/ImageCaptcha.vue'
import TurnstileCaptcha from '../../components/captcha/TurnstileCaptcha.vue'
import CheckoutManualForm from '../../components/checkout/CheckoutManualForm.vue'
import CheckoutPersonalCoupons from '../../components/checkout/CheckoutPersonalCoupons.vue'
import EmptyState from '../../components/EmptyState.vue'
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
  checkoutMode, checkoutLoginTo, canGuestCheckout, isGuestCheckout, guestEmail, guestPassword,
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
