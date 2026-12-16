package io.w4y.fabrik.core.protocol

import java.math.BigInteger
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class P256CurveTest {
    @Test
    fun generatorAndSpakePointsAreOnCurve() {
        assertTrue(P256Curve.isOnCurve(P256Curve.G))
        assertTrue(P256Curve.isOnCurve(P256Curve.M))
        assertTrue(P256Curve.isOnCurve(P256Curve.N))
        assertFalse(P256Curve.isOnCurve(P256Curve.INFINITY))
        assertEquals(BigInteger(GX_HEX, HEX_RADIX), P256Curve.G.x)
        assertEquals(BigInteger(GY_HEX, HEX_RADIX), P256Curve.G.y)
        assertEquals(BigInteger(MX_HEX, HEX_RADIX), P256Curve.M.x)
        assertFalse(P256Curve.M.y.testBit(0), "M must use the even y root")
        assertTrue(P256Curve.N.y.testBit(0), "N must use the odd y root")
        val decompressedM = P256Curve.decompressPoint(HexCodec.decode(M_COMPRESSED_HEX))
        val decompressedN = P256Curve.decompressPoint(HexCodec.decode(N_COMPRESSED_HEX))
        assertEquals(P256Curve.M, decompressedM)
        assertEquals(P256Curve.N, decompressedN)
    }

    @Test
    fun uncompressedPointsRoundTrip() {
        val points = listOf(P256Curve.G, P256Curve.M, P256Curve.N)
        for (point in points) {
            val encoded = P256Curve.encodeUncompressed(point)
            assertEquals(UNCOMPRESSED_POINT_BYTES, encoded.size)
            assertEquals(UNCOMPRESSED_PREFIX, encoded[0])
            assertEquals(point, P256Curve.decodeUncompressed(encoded))
        }
        val encodedG = HexCodec.encode(P256Curve.encodeUncompressed(P256Curve.G))
        assertEquals("04$GX_HEX$GY_HEX", encodedG)
    }

    @Test
    fun groupArithmeticIdentities() {
        val doubleG = P256Curve.add(P256Curve.G, P256Curve.G)
        val twoG = P256Curve.scalarMultiply(BigInteger.valueOf(2), P256Curve.G)
        assertEquals(twoG, doubleG)
        assertEquals(TWO_G_X_HEX, doubleG.x.toString(HEX_RADIX))
        assertEquals(TWO_G_Y_HEX, doubleG.y.toString(HEX_RADIX))
        assertTrue(P256Curve.isOnCurve(doubleG))
        assertEquals(P256Curve.INFINITY, P256Curve.add(P256Curve.G, P256Curve.negate(P256Curve.G)))
        assertEquals(P256Curve.INFINITY, P256Curve.subtract(P256Curve.M, P256Curve.M))
        assertEquals(P256Curve.G, P256Curve.add(P256Curve.G, P256Curve.INFINITY))
        assertEquals(P256Curve.M, P256Curve.add(P256Curve.INFINITY, P256Curve.M))
        assertEquals(P256Curve.INFINITY, P256Curve.negate(P256Curve.INFINITY))
    }

    @Test
    fun orderMultiplesYieldInfinity() {
        assertEquals(P256Curve.INFINITY, P256Curve.scalarMultiply(P256Curve.ORDER, P256Curve.G))
        assertEquals(P256Curve.INFINITY, P256Curve.scalarMultiply(BigInteger.ZERO, P256Curve.G))
        val orderMinusOne = P256Curve.ORDER.subtract(BigInteger.ONE)
        assertEquals(
            P256Curve.negate(P256Curve.G),
            P256Curve.scalarMultiply(orderMinusOne, P256Curve.G),
        )
        assertTrue(P256Curve.isOnCurve(P256Curve.scalarMultiply(orderMinusOne, P256Curve.M)))
        assertEquals(
            P256Curve.INFINITY,
            P256Curve.scalarMultiply(P256Curve.ORDER, P256Curve.M),
        )
    }

    @Test
    fun scalarEncodingValidatesRange() {
        assertEquals(32, P256Curve.encodeScalar(BigInteger.ZERO).size)
        assertEquals(32, P256Curve.encodeScalar(BigInteger.ONE).size)
        assertEquals(32, P256Curve.encodeScalar(P256Curve.ORDER.subtract(BigInteger.ONE)).size)
        assertFailsWith<IllegalArgumentException> { P256Curve.encodeScalar(P256Curve.ORDER) }
        assertFailsWith<IllegalArgumentException> { P256Curve.encodeScalar(BigInteger.valueOf(-1)) }
        assertFailsWith<IllegalArgumentException> {
            P256Curve.scalarMultiply(BigInteger.valueOf(-1), P256Curve.G)
        }
        val tooLarge = BigInteger.ONE.shiftLeft(SCALAR_BITS)
        assertFailsWith<IllegalArgumentException> {
            P256Curve.scalarMultiply(tooLarge, P256Curve.G)
        }
        val infinityMultiple = P256Curve.scalarMultiply(BigInteger.ZERO, P256Curve.INFINITY)
        assertEquals(P256Curve.INFINITY, infinityMultiple)
    }

    @Test
    fun decodeUncompressedRejectsMalformedPoints() {
        val valid = P256Curve.encodeUncompressed(P256Curve.G)
        val offCurve = valid.copyOf().also { it[64] = (it[64].toInt() xor 1).toByte() }
        val malformed = listOf(
            ByteArray(0),
            ByteArray(64),
            ByteArray(66),
            ByteArray(65),
            ByteArray(UNCOMPRESSED_POINT_BYTES).also { it[0] = 0x04.toByte() },
            valid.copyOf().also { it[0] = 0x02.toByte() },
            offCurve,
        )
        for (bytes in malformed) {
            assertFailsWith<IllegalArgumentException>("expected rejection for ${bytes.size} bytes") {
                P256Curve.decodeUncompressed(bytes)
            }
        }
    }

    @Test
    fun decodeUncompressedRejectsOutOfRangeCoordinates() {
        val xAtPrime = uncompressedHex(P256Curve.PRIME, P256Curve.G.y)
        val yAtPrime = uncompressedHex(P256Curve.G.x, P256Curve.PRIME)
        assertFailsWith<IllegalArgumentException> {
            P256Curve.decodeUncompressed(HexCodec.decode(xAtPrime))
        }
        assertFailsWith<IllegalArgumentException> {
            P256Curve.decodeUncompressed(HexCodec.decode(yAtPrime))
        }
    }

    @Test
    fun decompressPointRejectsInvalidInput() {
        val badInputs = listOf(
            ByteArray(0),
            ByteArray(32),
            ByteArray(34),
            ByteArray(COMPRESSED_POINT_BYTES),
            HexCodec.decode("04$MX_HEX"),
            HexCodec.decode("02$PRIME_HEX"),
            HexCodec.decode(NON_RESIDUE_COMPRESSED),
        )
        for (input in badInputs) {
            assertFailsWith<IllegalArgumentException>("expected rejection for ${input.size} bytes") {
                P256Curve.decompressPoint(input)
            }
        }
    }

    @Test
    fun encodeUncompressedRejectsInfinity() {
        assertFailsWith<IllegalArgumentException> {
            P256Curve.encodeUncompressed(P256Curve.INFINITY)
        }
        assertFailsWith<IllegalArgumentException> {
            P256Curve.encodeUncompressed(P256Curve.Point.INFINITY)
        }
    }

    private fun uncompressedHex(x: BigInteger, y: BigInteger): String =
        "04" + padCoordinate(x) + padCoordinate(y)

    private fun padCoordinate(value: BigInteger): String =
        value.toString(HEX_RADIX).padStart(COORDINATE_HEX_LENGTH, '0')

    private companion object {
        const val HEX_RADIX = 16
        const val UNCOMPRESSED_POINT_BYTES = 65
        const val COMPRESSED_POINT_BYTES = 33
        const val SCALAR_BITS = 256
        const val COORDINATE_HEX_LENGTH = 64
        const val UNCOMPRESSED_PREFIX: Byte = 0x04
        const val GX_HEX =
            "6b17d1f2e12c4247f8bce6e563a440f277037d812deb33a0f4a13945d898c296"
        const val GY_HEX =
            "4fe342e2fe1a7f9b8ee7eb4a7c0f9e162bce33576b315ececbb6406837bf51f5"
        const val MX_HEX =
            "886e2f97ace46e55ba9dd7242579f2993b64e16ef3dcab95afd497333d8fa12f"
        const val M_COMPRESSED_HEX =
            "02886e2f97ace46e55ba9dd7242579f2993b64e16ef3dcab95afd497333d8fa12f"
        const val N_COMPRESSED_HEX =
            "03d8bbd6c639c62937b04d997f38c3770719c629d7014d49a24b4f98baa1292b49"
        const val TWO_G_X_HEX =
            "7cf27b188d034f7e8a52380304b51ac3c08969e277f21b35a60b48fc47669978"
        const val TWO_G_Y_HEX =
            "7775510db8ed040293d9ac69f7430dbba7dade63ce982299e04b79d227873d1"
        const val PRIME_HEX =
            "ffffffff00000001000000000000000000000000ffffffffffffffffffffffff"
        val NON_RESIDUE_COMPRESSED = "02" + "00".repeat(31) + "01"
    }
}
