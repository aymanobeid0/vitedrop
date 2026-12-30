package com.vitedrop.app.ui

import android.animation.Animator
import android.animation.AnimatorSet
import android.animation.ObjectAnimator
import android.animation.ValueAnimator
import android.annotation.SuppressLint
import android.view.MotionEvent
import android.view.View
import android.view.animation.AccelerateDecelerateInterpolator
import android.view.animation.DecelerateInterpolator
import android.view.animation.OvershootInterpolator

object UiAnimator {
    private val activeAnimators = mutableListOf<Animator>()

    /**
     * Adds a tactile 3D press effect (slight tilt, scale, and Z-depth press) with spring-back.
     */
    @SuppressLint("ClickableViewAccessibility")
    fun attach3DPress(view: View) {
        view.cameraDistance = 8000f * view.resources.displayMetrics.density
        view.setOnTouchListener { v, event ->
            when (event.actionMasked) {
                MotionEvent.ACTION_DOWN -> {
                    v.animate()
                        .scaleX(0.96f)
                        .scaleY(0.96f)
                        .rotationX(4f)
                        .translationZ(-6f)
                        .setDuration(110L)
                        .setInterpolator(DecelerateInterpolator())
                        .start()
                }
                MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
                    v.animate()
                        .scaleX(1f)
                        .scaleY(1f)
                        .rotationX(0f)
                        .translationZ(0f)
                        .setDuration(240L)
                        .setInterpolator(OvershootInterpolator(1.6f))
                        .start()
                }
            }
            false
        }
    }

    /** Starts subtle 3D levitation on Phone/PC tiles and a traveling pulse dot across the link. */
    fun startFloatingHero(phoneTile: View, pcTile: View, track: View, pulseDot: View) {
        stopAll()
        val density = phoneTile.resources.displayMetrics.density
        phoneTile.cameraDistance = 8000f * density
        pcTile.cameraDistance = 8000f * density

        val phoneFloat = ObjectAnimator.ofFloat(phoneTile, View.TRANSLATION_Y, -4f * density, 4f * density).apply {
            duration = 2200L
            repeatCount = ValueAnimator.INFINITE
            repeatMode = ValueAnimator.REVERSE
            interpolator = AccelerateDecelerateInterpolator()
        }
        val phoneTilt = ObjectAnimator.ofFloat(phoneTile, View.ROTATION_Y, -6f, 6f).apply {
            duration = 2600L
            repeatCount = ValueAnimator.INFINITE
            repeatMode = ValueAnimator.REVERSE
            interpolator = AccelerateDecelerateInterpolator()
        }
        val pcFloat = ObjectAnimator.ofFloat(pcTile, View.TRANSLATION_Y, 4f * density, -4f * density).apply {
            duration = 2400L
            repeatCount = ValueAnimator.INFINITE
            repeatMode = ValueAnimator.REVERSE
            interpolator = AccelerateDecelerateInterpolator()
        }
        val pcTilt = ObjectAnimator.ofFloat(pcTile, View.ROTATION_Y, 6f, -6f).apply {
            duration = 2800L
            repeatCount = ValueAnimator.INFINITE
            repeatMode = ValueAnimator.REVERSE
            interpolator = AccelerateDecelerateInterpolator()
        }

        val set = AnimatorSet().apply {
            playTogether(phoneFloat, phoneTilt, pcFloat, pcTilt)
            start()
        }
        activeAnimators.add(set)

        track.post {
            val distance = (track.width - pulseDot.width).coerceAtLeast(1).toFloat()
            val beam = ObjectAnimator.ofFloat(pulseDot, View.TRANSLATION_X, 0f, distance).apply {
                duration = 1600L
                repeatCount = ValueAnimator.INFINITE
                repeatMode = ValueAnimator.RESTART
                interpolator = AccelerateDecelerateInterpolator()
            }
            val fade = ObjectAnimator.ofFloat(pulseDot, View.ALPHA, 0.25f, 1f, 0.25f).apply {
                duration = 1600L
                repeatCount = ValueAnimator.INFINITE
                repeatMode = ValueAnimator.RESTART
            }
            val beamSet = AnimatorSet().apply {
                playTogether(beam, fade)
                start()
            }
            activeAnimators.add(beamSet)
        }
    }

    fun stopAll() {
        for (anim in activeAnimators) {
            anim.cancel()
        }
        activeAnimators.clear()
    }

    /** Smoothly reveals the active screen with subtle 3D scale and vertical settle. */
    fun animateScreenTransition(toShow: View, toHide: List<View>) {
        toHide.forEach { v ->
            v.animate().cancel()
            v.visibility = View.GONE
        }
        if (toShow.visibility == View.VISIBLE && toShow.alpha > 0.99f) return
        toShow.animate().cancel()
        toShow.alpha = 0f
        toShow.translationY = 24f * toShow.resources.displayMetrics.density
        toShow.scaleX = 0.97f
        toShow.scaleY = 0.97f
        toShow.visibility = View.VISIBLE
        toShow.animate()
            .alpha(1f)
            .translationY(0f)
            .scaleX(1f)
            .scaleY(1f)
            .setDuration(280L)
            .setInterpolator(DecelerateInterpolator(1.6f))
            .start()
    }

    /** Subtle staggered entrance for dashboard action cards. */
    fun animateStaggeredCards(cards: List<View>) {
        val density = cards.firstOrNull()?.resources?.displayMetrics?.density ?: 1f
        cards.forEachIndexed { idx, card ->
            card.alpha = 0f
            card.translationY = 18f * density
            card.animate()
                .alpha(1f)
                .translationY(0f)
                .setStartDelay(idx * 55L)
                .setDuration(260L)
                .setInterpolator(OvershootInterpolator(1.1f))
                .start()
        }
    }
}
