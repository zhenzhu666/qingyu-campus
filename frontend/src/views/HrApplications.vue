<script setup lang="ts">
import { useRoute } from 'vue-router'
import ApplicationRecords from './ApplicationRecords.vue'
const id = useRoute().params.id as string | undefined
</script>
<template>
  <ApplicationRecords :job-id="id" hr>
    <template #heading="{ title }"
      ><h1>收到的投递</h1>
      <p>{{ title || '全部岗位' }}</p></template
    >
    <template #empty
      ><h2>暂时没有收到投递</h2>
      <p>学生投递这个岗位后，简历会显示在这里。</p></template
    >
  </ApplicationRecords>
</template>
