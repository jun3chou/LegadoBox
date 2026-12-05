package com.kindledrop.app

import com.kindledrop.app.model.DetectedAction
import com.kindledrop.app.util.FileClassifier
import org.junit.Assert.assertEquals
import org.junit.Test

class FileClassifierTest {
    @Test
    fun classifyFilesCorrectly() {
        assertEquals(DetectedAction.UPDATE, FileClassifier.classify("kindle-legado-0.3.0.zip"))
        assertEquals(DetectedAction.UPDATE, FileClassifier.classify("something.zip"))
        assertEquals(DetectedAction.SOURCES, FileClassifier.classify("sources.json"))
        assertEquals(DetectedAction.SOURCES, FileClassifier.classify("shuyuan"))
        assertEquals(DetectedAction.BOOKS, FileClassifier.classify("卡拉马佐夫兄弟.epub"))
        assertEquals(DetectedAction.BOOKS, FileClassifier.classify("三体.txt"))
    }
}
